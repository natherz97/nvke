// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dsx-ai-factory/nvke/controller/api"
	"github.com/dsx-ai-factory/nvke/controller/internal/db"
)

func TestGetAPIEndpointFromCreateRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     *api.CreateClusterRequest
		want    string
		wantErr string
	}{
		{name: "legacy controlPlaneVIP is trimmed", req: lbRequest(nil, " 172.31.0.10 "), want: "172.31.0.10"},
		{name: "no endpoint", req: lbRequest(nil, "")},
		{name: "no controlPlaneConfig uses the legacy field", req: &api.CreateClusterRequest{ControlPlaneVIP: "172.31.0.10"}, want: "172.31.0.10"},
		{name: "external", req: lbRequest(externalLB("172.31.0.11"), ""), want: "172.31.0.11"},
		{name: "kubeVIP", req: lbRequest(kubeVIPLB("172.31.0.12"), ""), want: "172.31.0.12"},
		{name: "firstMachineIP has no address", req: lbRequest(firstMachineIPLB(), "")},
		{name: "external host is trimmed", req: lbRequest(externalLB(" 172.31.0.11 "), ""), want: "172.31.0.11"},
		{name: "kubeVIP vip is trimmed", req: lbRequest(kubeVIPLB(" 172.31.0.12 "), ""), want: "172.31.0.12"},
		{name: "empty loadBalancer", req: lbRequest(&api.LoadBalancer{}, ""), wantErr: "exactly one of external, kubeVIP or firstMachineIP"},
		{
			name:    "external and kubeVIP",
			req:     lbRequest(&api.LoadBalancer{External: &api.ExternalLoadBalancer{Host: "172.31.0.11"}, KubeVIP: &api.KubeVIPLoadBalancer{Vip: "172.31.0.12"}}, ""),
			wantErr: "exactly one",
		},
		{
			name: "all three options",
			req: lbRequest(&api.LoadBalancer{
				External:       &api.ExternalLoadBalancer{Host: "172.31.0.11"},
				KubeVIP:        &api.KubeVIPLoadBalancer{Vip: "172.31.0.12"},
				FirstMachineIP: &api.FirstMachineIPLoadBalancer{},
			}, ""),
			wantErr: "exactly one",
		},
		{
			name: "kubeVIP with a matching controlPlaneVIP",
			req:  lbRequest(kubeVIPLB("172.31.0.10"), "172.31.0.10"),
			want: "172.31.0.10",
		},
		{
			name: "external with a matching controlPlaneVIP",
			req:  lbRequest(externalLB("172.31.0.11"), " 172.31.0.11 "),
			want: "172.31.0.11",
		},
		{
			name:    "loadBalancer with a different controlPlaneVIP",
			req:     lbRequest(kubeVIPLB("172.31.0.12"), "172.31.0.10"),
			wantErr: `controlPlaneVIP "172.31.0.10" must equal the address in controlPlaneConfig.loadBalancer ("172.31.0.12")`,
		},
		{
			name:    "firstMachineIP with controlPlaneVIP",
			req:     lbRequest(firstMachineIPLB(), "172.31.0.10"),
			wantErr: "controlPlaneVIP cannot be combined with controlPlaneConfig.loadBalancer.firstMachineIP",
		},
		{name: "empty external host", req: lbRequest(externalLB(""), ""), wantErr: "controlPlaneConfig.loadBalancer.external.host must not be empty"},
		{name: "whitespace-only kubeVIP vip", req: lbRequest(kubeVIPLB("  "), ""), wantErr: "controlPlaneConfig.loadBalancer.kubeVIP.vip must not be empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getAPIEndpointFromCreateRequest(tt.req)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// Only the chosen option is stored, and an address is trimmed when stored.
func TestDBLoadBalancerFromAPI_StoredForm(t *testing.T) {
	tests := []struct {
		name string
		in   *api.LoadBalancer
		want *db.LoadBalancer
	}{
		{name: "nil", in: nil, want: nil},
		{
			name: "external, trimmed",
			in:   externalLB(" 172.31.0.11 "),
			want: &db.LoadBalancer{External: &db.ExternalLoadBalancer{Host: "172.31.0.11"}},
		},
		{
			name: "kubeVIP",
			in:   kubeVIPLB("172.31.0.12"),
			want: &db.LoadBalancer{KubeVIP: &db.KubeVIPLoadBalancer{VIP: "172.31.0.12"}},
		},
		{
			name: "firstMachineIP",
			in:   firstMachineIPLB(),
			want: &db.LoadBalancer{FirstMachineIP: &db.FirstMachineIPLoadBalancer{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, dbLoadBalancerFromAPI(tt.in))
		})
	}
}

func TestLoadBalancerFirstMachineIP_JSON(t *testing.T) {
	out, err := json.Marshal(firstMachineIPLB())
	require.NoError(t, err)
	assert.JSONEq(t, `{"firstMachineIP":{}}`, string(out))

	var decoded api.LoadBalancer
	require.NoError(t, json.Unmarshal(out, &decoded))
	require.NotNil(t, decoded.FirstMachineIP, "an empty object must still select firstMachineIP")
	assert.Nil(t, decoded.External)
	assert.Nil(t, decoded.KubeVIP)
}

func externalLB(host string) *api.LoadBalancer {
	return &api.LoadBalancer{External: &api.ExternalLoadBalancer{Host: host}}
}

func kubeVIPLB(vip string) *api.LoadBalancer {
	return &api.LoadBalancer{KubeVIP: &api.KubeVIPLoadBalancer{Vip: vip}}
}

func firstMachineIPLB() *api.LoadBalancer {
	return &api.LoadBalancer{FirstMachineIP: &api.FirstMachineIPLoadBalancer{}}
}

// lbRequest builds a create request that carries only the endpoint fields.
func lbRequest(lb *api.LoadBalancer, legacyVIP string) *api.CreateClusterRequest {
	return &api.CreateClusterRequest{
		ControlPlaneVIP:    legacyVIP,
		ControlPlaneConfig: &api.CreateClusterControlPlaneConfig{DesiredCount: 1, LoadBalancer: lb},
	}
}

// lbForgeRequest builds a valid Forge create request with three control-plane
// nodes and the given endpoint fields.
func lbForgeRequest(lb *api.LoadBalancer, legacyVIP string) *api.CreateClusterRequest {
	req := validForgeCreateClusterRequest()
	req.ControlPlaneConfig = validForgeControlPlaneConfig()
	req.ControlPlaneConfig.LoadBalancer = lb
	req.ControlPlaneVIP = legacyVIP
	return req
}
