package client

import "github.com/NlightN22/xray-p2p/go/internal/heartbeat"

func runtimeDesiredToClientInstallState(desired runtimeDesired) clientInstallState {
	state := clientInstallState{
		EndpointGroups: desired.EndpointGroups,
		Redirects:      desired.Redirects,
		Reverse:        desired.Reverse,
		Forwards:       desired.Forwards,
	}
	if len(desired.Endpoints) > 0 {
		state.Endpoints = make([]clientEndpointRecord, 0, len(desired.Endpoints))
		for _, ep := range desired.Endpoints {
			state.Endpoints = append(state.Endpoints, clientEndpointRecord{
				Profile:              ep.Profile,
				Protocol:             ep.Protocol,
				Transport:            ep.Transport,
				Security:             ep.Security,
				Flow:                 ep.Flow,
				XHTTP:                ep.XHTTP,
				Hostname:             ep.Hostname,
				Address:              ep.Address,
				Tag:                  ep.Tag,
				Port:                 ep.Port,
				User:                 ep.User,
				Password:             ep.Credential,
				Disabled:             ep.Disabled,
				ServerName:           ep.ServerName,
				AllowInsecure:        ep.AllowInsecure,
				PinnedPeerCertSHA256: ep.PinnedPeerCertSHA256,
				VerifyPeerCertByName: ep.VerifyPeerCertByName,
				HeartbeatMode:        heartbeat.Mode(ep.HeartbeatMode),
				ALPN:                 normalizeALPN(ep.ALPN),
				CommunicationPort:    ep.CommunicationPort,
				CommunicationPath:    ep.CommunicationPath,
			})
		}
	}
	state.normalize()
	return state
}
