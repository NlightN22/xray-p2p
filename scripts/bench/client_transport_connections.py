import concurrent.futures as cf
import hashlib, json, os, pathlib, socket, socketserver, subprocess as sp, tempfile, threading, time, statistics, re, shutil

repo = pathlib.Path(__file__).resolve().parents[2]
xray = pathlib.Path(os.environ.get('XP2P_XRAY_BIN', str(repo / 'distro/linux/bundle/x86_64/xray')))
if not os.access(xray, os.X_OK):
    raise SystemExit('A runnable Linux Xray binary is required (XP2P_XRAY_BIN).')
if not shutil.which('ss'):
    raise SystemExit('iproute2 ss is required for hub-specific retransmit counters.')
print(sp.check_output([xray, 'version'], text=True).splitlines()[0], flush=True)
client_id = '550e8400-e29b-41d4-a716-446655440000'
host = '127.0.0.1'

def available_port():
    with socket.socket() as sock:
        sock.bind((host, 0))
        return sock.getsockname()[1]

class EchoServer(socketserver.ThreadingTCPServer):
    request_queue_size = 256
class Echo(socketserver.BaseRequestHandler):
    def handle(self):
        while payload := self.request.recv(1024):
            self.request.sendall(payload)

def read_exact(sock, size):
    parts = bytearray()
    while len(parts) < size:
        more = sock.recv(size-len(parts))
        if not more:
            raise EOFError('unexpected SOCKS EOF')
        parts.extend(more)
    return parts

with tempfile.TemporaryDirectory() as folder, EchoServer((host, 0), Echo) as echo:
    threading.Thread(target=echo.serve_forever, daemon=True).start()
    directory = pathlib.Path(folder)
    cert, key = directory/'cert.pem', directory/'key.pem'
    sp.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', key, '-out', cert,
            '-days', '1', '-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost'],
           check=True, capture_output=True)
    env = dict(os.environ, SSL_CERT_FILE=str(cert), GOMAXPROCS='1')
    profiles = [('Trojan no Mux', 'trojan-baseline'), ('Trojan Mux 128', 'trojan'), ('XHTTP XMUX 1', 'stream-one')]
    for (name, profile), n in [(profile, n) for n in (32,128) for profile in profiles]:
        mode = profile if profile == 'stream-one' else ''
        client_bin = server_bin = xray
        hub_port, socks_port = available_port(), available_port()
        def stream(server):
            tls = {'alpn': ['h2' if mode else 'http/1.1']}
            result = {'network':'xhttp' if mode else 'raw', 'security':'tls', 'tlsSettings':tls}
            if server:
                tls['certificates'] = [{'certificateFile':str(cert),'keyFile':str(key)}]
            else:
                tls['serverName'] = 'localhost'
                tls['pinnedPeerCertSha256'] = hashlib.sha256(sp.check_output(['openssl','x509','-in',cert,'-outform','der'])).hexdigest()
            if mode:
                result['xhttpSettings'] = {'path':'/lab', 'mode':mode}
                if not server:
                    result['xhttpSettings']['xmux'] = {'maxConnections':1}
            return result
        user = {'id': client_id}
        if not mode:
            user['flow'] = 'xtls-rprx-vision'
        server_config = {'log':{'loglevel':'warning'},'inbounds':[{'listen':host, 'port':hub_port, 'protocol':'vless',
                           'settings':{'decryption':'none','clients':[user]},'streamSettings':stream(True)}],
                         'outbounds':[{'protocol':'freedom','settings':{'finalRules':[{'action':'allow','ip':['127.0.0.1']}]}}]}
        client_config = {'log':{'loglevel':'warning'},'inbounds':[{'listen':host,'port':socks_port,'protocol':'socks','settings':{'udp':False}}],
                         'outbounds':[{'protocol':'vless','settings':{'vnext':[{
                             'address':host,'port':hub_port,'users':[dict(user,encryption='none')]}]},
                             'streamSettings':stream(False)}]}
        if profile in ('trojan', 'trojan-baseline'):
            server_config['inbounds'][0].update(protocol='trojan', settings={'clients':[{'password':'lab-example'}]})
            client_config['outbounds'][0].update(protocol='trojan',
                settings={'servers':[{'address':host,'port':hub_port,'password':'lab-example'}]},
                mux={'enabled':profile == 'trojan','concurrency':128,'xudpConcurrency':-1,'xudpProxyUDP443':'skip'})
        processes = []
        try:
            for suffix, binary, config in [('hub', server_bin, server_config), ('router', client_bin, client_config)]:
                path = directory/f'{suffix}.json'
                path.write_text(json.dumps(config))
                command = [binary, 'run', '-config', path]
                sp.run(command+['-test'], env=env, check=True, capture_output=True)
                with (directory/f'{suffix}.log').open('w') as log:
                    if suffix == 'router':
                        command = ['taskset','-c',str(min(os.sched_getaffinity(0))),*command]
                    processes.append(sp.Popen(command, env=env, stdout=log, stderr=sp.STDOUT))
            time.sleep(.6)
            pid = processes[1].pid
            def rss_mib():
                data = pathlib.Path(f'/proc/{pid}/status').read_text().splitlines()
                return int(next(line.split()[1] for line in data if line.startswith('VmRSS:')))/1024
            def cpu_ticks():
                data = pathlib.Path(f'/proc/{pid}/stat').read_text().rsplit(')',1)[1].split()
                return int(data[11])+int(data[12])
            rss_baseline = rss_mib()
            def probe():
                sock = socket.create_connection((host,socks_port), timeout=10)
                sock.sendall(b'\x05\x01\x00')
                assert read_exact(sock,2)==b'\x05\x00'
                sock.sendall(b'\x05\x01\x00\x01'+socket.inet_aton(host)+echo.server_address[1].to_bytes(2,'big'))
                assert read_exact(sock,10)[:2]==b'\x05\x00'
                sock.sendall(b'probe')
                assert read_exact(sock,5)==b'probe'
                return sock
            with cf.ThreadPoolExecutor(max_workers=n) as pool:
                flows = list(pool.map(lambda _: probe(), range(n)))
                duration = 5
                payload = bytes(16384)
                deadline = time.monotonic() + duration
                def traffic(sock):
                    total = 0
                    latencies = []
                    while time.monotonic() < deadline:
                        request_start = time.perf_counter()
                        sock.sendall(payload)
                        assert read_exact(sock,len(payload)) == payload
                        latencies.append(1000 * (time.perf_counter() - request_start))
                        total += len(payload)
                    return total, latencies
                start = time.monotonic()
                ticks = cpu_ticks()
                jobs = [pool.submit(traffic,sock) for sock in flows]
                sockets, syn_sent, rss, hub_retransmits = [], [], [], []
                seen_inodes = set()
                initial_inodes = None
                def retransmits():
                    lines = pathlib.Path('/proc/net/snmp').read_text().splitlines()
                    for index, line in enumerate(lines):
                        if line.startswith('Tcp:'):
                            return int(dict(zip(line.split()[1:], lines[index+1].split()[1:]))['RetransSegs'])
                retries_before = retransmits()
                while time.monotonic() < deadline:
                    rows = [row.split() for name_ in ('tcp','tcp6') for row in pathlib.Path('/proc/net/'+name_).read_text().splitlines()[1:]]
                    inodes = {row[9] for row in rows if row[2].endswith(f':{hub_port:04X}') and row[3] == '01'}
                    if initial_inodes is None: initial_inodes = set(inodes)
                    seen_inodes.update(inodes)
                    sockets.append(sum(row[2].endswith(f':{hub_port:04X}') and row[3]=='01' for row in rows))
                    syn_sent.append(sum(row[2].endswith(f':{hub_port:04X}') and row[3]=='02' for row in rows))
                    info = sp.check_output(['ss', '-tinH', 'dst', ':' + str(hub_port)], text=True)
                    hub_retransmits.append(sum(int(value) for value in re.findall(r'retrans:\d+/(\d+)', info)))
                    rss.append(rss_mib())
                    time.sleep(.5)
                results = [job.result() for job in jobs]
                transferred = sum(result[0] for result in results)
                latencies = sorted(value for result in results for value in result[1])
                p95 = latencies[min(len(latencies)-1, int(len(latencies)*.95))]
                elapsed = time.monotonic()-start
                cpu = 100*(cpu_ticks()-ticks)/(os.sysconf('SC_CLK_TCK')*elapsed)
                print(f'{name} n={n}: SOCKS={len(flows)}/{n}, TCP established min/max={min(sockets)}/{max(sockets)}, SYN-SENT max={max(syn_sent)}, reconnects after warmup={len(seen_inodes - initial_inodes)}, hub retransmitted segments during samples={max(hub_retransmits)-hub_retransmits[0]}, TCP retransmitted segments (host)={retransmits()-retries_before}, application retries=0, RSS idle/peak={rss_baseline:.1f}/{max(rss):.1f} MiB, CPU={cpu:.1f}% of one core, echo={transferred/(1024**2*elapsed):.1f} MiB/s, echo RTT median/p95={statistics.median(latencies):.2f}/{p95:.2f} ms',flush=True)
            for flow in flows:
                flow.close()
        except Exception as err:
            print(f'{name}: {err!r}',flush=True)
            for log in directory.glob('*.log'):
                print(log.read_text()[-800:],flush=True)
            raise
        finally:
            for process in processes:
                process.terminate()
                try:
                    process.wait(timeout=10)
                except sp.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
    echo.shutdown()
