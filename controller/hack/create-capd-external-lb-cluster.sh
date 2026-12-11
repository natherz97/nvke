#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Creates a local CAPD cluster whose API endpoint is an external load balancer,
# from cli/examples/capd-external-lb-cluster.yaml. That file defines the cluster;
# this script picks a VIP no cluster is using, swaps it and the cluster name in,
# and runs `nvkectl create cluster -f -`.
#
# Prerequisites, from controller/:
#   make capd-up
#       Kind management cluster with CAPI and CAPD.
#   cp .env.tilt.example .env.tilt
#       Once; fill in the credentials it declares.
#   tilt up
#       Deploys postgres, Temporal, SPIRE and the NVKE controller from local
#       source, with the default capd and bgp-containers providers. The
#       controller's REST API, Swagger UI at /api/docs and metrics are served
#       on localhost:8080. The API enforces authentication under Tilt.
#   nvkectl config set-site --name local --url http://localhost:8080 --kubeconfig ~/.kube/config
#       Points nvkectl at that API. It mints its token from the Kind kubeconfig.
#
# Usage: CLUSTER_NAME=ext-a ./hack/create-capd-external-lb-cluster.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Defines first_available_control_plane_vip, which create-capd-cluster.sh also uses.
# shellcheck disable=SC1091
source "${SCRIPT_DIR}/control-plane-vip.sh"

EXAMPLE_FILE="${SCRIPT_DIR}/../../cli/examples/capd-external-lb-cluster.yaml"
EXAMPLE_VIP="172.31.1.250"      # written twice in the example: external.host and VIP=
EXAMPLE_NAME="my-cluster-ext"   # written twice in the example: name and the DockerCluster

CLUSTER_NAME="${CLUSTER_NAME:-capd-ext}"
# The VIP pool the local bgp-containers FRR learns, and the first address to try in it.
DEFAULT_VIP_RANGE="${DEFAULT_VIP_RANGE:-172.31.1.0/24}"
FIRST_CONTROL_PLANE_VIP="${FIRST_CONTROL_PLANE_VIP:-172.31.1.1}"
API_BASE_URL="${API_BASE_URL:-http://localhost:8080/api}"
TOKEN="$("${SCRIPT_DIR}/nvke-token.sh")"   # prints nothing when API authentication is off

# An external-mode cluster records its address under loadBalancer, not controlPlaneVIP,
# so read both for the allocator.
CLUSTERS="$(curl ${TOKEN:+-H "Authorization: Bearer ${TOKEN}"} -fsS "${API_BASE_URL%/}/clusters" |
  jq '{clusters: [.clusters[]? | {controlPlaneVIP: (
    .controlPlaneVIP // .controlPlaneConfig.loadBalancer.external.host // .controlPlaneConfig.loadBalancer.kubeVIP.vip)}]}')"
VIP="${CONTROL_PLANE_VIP:-$(first_available_control_plane_vip "${DEFAULT_VIP_RANGE}" "${CLUSTERS}" "${FIRST_CONTROL_PLANE_VIP}")}"

echo "Creating ${CLUSTER_NAME} with external load balancer VIP ${VIP}" >&2
sed -e "s/${EXAMPLE_VIP//./\\.}/${VIP}/g" -e "s/${EXAMPLE_NAME}/${CLUSTER_NAME}/g" "${EXAMPLE_FILE}" |
  "${NVKECTL:-nvkectl}" create cluster -f -
