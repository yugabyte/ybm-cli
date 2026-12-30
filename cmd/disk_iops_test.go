// Licensed to Yugabyte, Inc. under one or more contributor license
// agreements. See the NOTICE file distributed with this work for
// additional information regarding copyright ownership. Yugabyte
// licenses this file to you under the Apache License, Version 2.0
// (the "License"); you may not use this file except in compliance
// with the License.  You may obtain a copy of the License at
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package cmd_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	"github.com/onsi/gomega/ghttp"
	openapi "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

var _ = Describe("Disk IOPS", func() {

	const (
		accountPath     = "/api/public/v1/accounts/340af43a-8a7c-4659-9258-4876fd6a207b"
		clustersPath    = accountPath + "/projects/78d4459c-0f45-47a5-899a-45ddf43eba6e/clusters"
		clusterPath     = clustersPath + "/5f80730f-ba3f-4f7e-8c01-f8fa4c90dad8"
		readReplicaPath = clusterPath + "/read-replicas"
		trackID         = "6981a29d-8bce-45a7-ba95-efc7d3eeff84"
		vpcID           = "0a1b2c3d-0000-4000-8000-000000000001"
		region          = "test-region-1"
		regionInfo      = "region=" + region + ",num-nodes=1,num-cores=4,disk-size-gb=100"
		replicaInfo     = regionInfo + ",num-replicas=1"
	)

	var (
		server          *ghttp.Server
		responseAccount openapi.AccountResponse
		responseProject openapi.AccountResponse
		requestBody     []byte
	)

	iops := func(value int32) *int32 { return &value }

	captureRequest := func(w http.ResponseWriter, req *http.Request) {
		var err error
		requestBody, err = io.ReadAll(req.Body)
		Expect(err).ToNot(HaveOccurred())
	}

	setupServer := func(cloud string, currentIops *int32) {
		var cluster openapi.ClusterResponse
		Expect(loadJson("./test/fixtures/one-cluster.json", &cluster)).To(Succeed())
		cloudInfo := openapi.CloudInfo{Code: openapi.CloudEnum(cloud), Region: region}
		cluster.Data.Spec.SetCloudInfo(cloudInfo)
		cluster.Data.Spec.NetworkInfo.SetSingleTenantVpcId(vpcID)
		nodeInfo := openapi.NewClusterNodeInfo(4, 16384, 100)
		nodeInfo.DiskIops.Set(currentIops)
		cluster.Data.Spec.ClusterInfo.SetNodeInfo(*nodeInfo)
		regionNodeInfo := openapi.NewOptionalClusterNodeInfo(4, 16384, 100)
		regionNodeInfo.DiskIops.Set(currentIops)
		cluster.Data.Spec.ClusterRegionInfo[0].PlacementInfo.SetCloudInfo(cloudInfo)
		cluster.Data.Spec.ClusterRegionInfo[0].SetNodeInfo(*regionNodeInfo)

		replicaSpec := openapi.NewReadReplicaSpec(*openapi.NewPlacementInfo(cloudInfo, 1))
		replicaSpec.SetNodeInfo(*nodeInfo)
		replicas := openapi.NewReadReplicaListResponse(*openapi.NewReadReplicaData(
			[]openapi.ReadReplicaSpec{*replicaSpec},
			*openapi.NewReadReplicaDataInfo(
				[]openapi.Endpoint{{Region: region, AccessibilityType: openapi.ACCESSIBILITYTYPE_PRIVATE}},
				[]openapi.ClusterRegionInfoDetails{},
			),
		))

		track := map[string]interface{}{
			"spec": map[string]string{"name": "Production"},
			"info": map[string]string{"id": trackID},
		}
		nodeConfigurations := map[string]interface{}{
			"data": map[string]interface{}{
				region: []map[string]interface{}{
					{"num_cores": 4, "memory_mb": 16384, "included_disk_size_gb": 100, "num_azs": 3},
				},
			},
		}

		server.RouteToHandler(http.MethodGet, clustersPath, ghttp.RespondWithJSONEncoded(http.StatusOK,
			map[string]interface{}{"data": []openapi.ClusterData{cluster.GetData()}}))
		server.RouteToHandler(http.MethodGet, clusterPath, ghttp.RespondWithJSONEncoded(http.StatusOK, cluster))
		server.RouteToHandler(http.MethodGet, readReplicaPath, ghttp.RespondWithJSONEncoded(http.StatusOK, replicas))
		server.RouteToHandler(http.MethodGet, accountPath+"/software-tracks",
			ghttp.RespondWithJSONEncoded(http.StatusOK, map[string]interface{}{"data": []interface{}{track}}))
		server.RouteToHandler(http.MethodGet, accountPath+"/software-tracks/"+trackID,
			ghttp.RespondWithJSONEncoded(http.StatusOK, map[string]interface{}{"data": track}))
		server.RouteToHandler(http.MethodGet, accountPath+"/clusters/supported-node-configurations",
			ghttp.RespondWithJSONEncoded(http.StatusOK, nodeConfigurations))
		server.RouteToHandler(http.MethodGet, clusterPath+"/supported-node-configurations",
			ghttp.RespondWithJSONEncoded(http.StatusOK, nodeConfigurations))

		server.RouteToHandler(http.MethodPost, clustersPath,
			ghttp.CombineHandlers(captureRequest, ghttp.RespondWithJSONEncoded(http.StatusOK, cluster)))
		server.RouteToHandler(http.MethodPut, clusterPath,
			ghttp.CombineHandlers(captureRequest, ghttp.RespondWithJSONEncoded(http.StatusOK, cluster)))
		server.RouteToHandler(http.MethodPost, readReplicaPath,
			ghttp.CombineHandlers(captureRequest, ghttp.RespondWithJSONEncoded(http.StatusOK, replicas)))
		server.RouteToHandler(http.MethodPut, readReplicaPath,
			ghttp.CombineHandlers(captureRequest, ghttp.RespondWithJSONEncoded(http.StatusOK, replicas)))
	}

	run := func(args ...string) *gexec.Session {
		session, err := gexec.Start(exec.Command(compiledCLIPath, args...), GinkgoWriter, GinkgoWriter)
		Expect(err).ToNot(HaveOccurred())
		return session.Wait(10)
	}

	createCluster := func(cloud string, regionInfo string) *gexec.Session {
		return run("cluster", "create", "--cluster-name", "stunning-sole", "--cloud-provider", cloud,
			"--cluster-tier", "Dedicated", "--credentials", "username=admin,password=TestPass123",
			"--region-info", regionInfo)
	}
	updateCluster := func(_ string, regionInfo string) *gexec.Session {
		return run("cluster", "update", "--cluster-name", "stunning-sole", "--region-info", regionInfo)
	}
	createReplica := func(cloud string, replica string) *gexec.Session {
		return run("cluster", "read-replica", "create", "--cluster-name", "stunning-sole",
			"--replica", replica+",cloud-provider="+cloud)
	}
	updateReplica := func(cloud string, replica string) *gexec.Session {
		return run("cluster", "read-replica", "update", "--cluster-name", "stunning-sole",
			"--replica", replica+",cloud-provider="+cloud)
	}

	clusterNodeInfo := func(spec openapi.ClusterSpec) map[string]interface{} {
		Expect(spec.ClusterRegionInfo).To(HaveLen(1))
		return toMap(spec.ClusterRegionInfo[0].NodeInfo.Get())
	}
	createClusterNodeInfo := func() map[string]interface{} {
		var request openapi.CreateClusterRequest
		Expect(json.Unmarshal(requestBody, &request)).To(Succeed())
		return clusterNodeInfo(request.ClusterSpec)
	}
	updateClusterNodeInfo := func() map[string]interface{} {
		var spec openapi.ClusterSpec
		Expect(json.Unmarshal(requestBody, &spec)).To(Succeed())
		return clusterNodeInfo(spec)
	}
	replicaNodeInfo := func() map[string]interface{} {
		var specs []openapi.ReadReplicaSpec
		Expect(json.Unmarshal(requestBody, &specs)).To(Succeed())
		Expect(specs).To(HaveLen(1))
		return toMap(specs[0].NodeInfo.Get())
	}

	BeforeEach(func() {
		requestBody = nil
		var err error
		server, err = newGhttpServer(responseAccount, responseProject)
		Expect(err).ToNot(HaveOccurred())
		os.Setenv("YBM_HOST", fmt.Sprintf("http://%s", server.Addr()))
		os.Setenv("YBM_APIKEY", "test-token")
	})

	AfterEach(func() {
		server.Close()
	})

	for _, operation := range []struct {
		name     string
		options  string
		run      func(cloud string, options string) *gexec.Session
		nodeInfo func() map[string]interface{}
	}{
		{"cluster create", regionInfo, createCluster, createClusterNodeInfo},
		{"cluster update", regionInfo, updateCluster, updateClusterNodeInfo},
		{"read replica create", replicaInfo, createReplica, replicaNodeInfo},
		{"read replica update", replicaInfo, updateReplica, replicaNodeInfo},
	} {
		DescribeTable(operation.name+" sends the requested disk-iops",
			func(cloud string) {
				setupServer(cloud, iops(6000))
				session := operation.run(cloud, operation.options+",disk-iops=6000")
				Expect(session).To(gexec.Exit(0))
				Expect(operation.nodeInfo()).To(HaveKeyWithValue("disk_iops", BeNumerically("==", 6000)))
				Expect(string(session.Out.Contents())).To(ContainSubstring("4 / 16GB / 100GB / 6000"))
			},
			Entry("on AWS", "AWS"),
			Entry("on GCP", "GCP"),
			Entry("on Azure", "AZURE"),
		)

		// The API keeps the current IOPS of a region when the request has no disk_iops.
		DescribeTable(operation.name+" without disk-iops leaves disk_iops out of the request",
			func(cloud string, currentIops *int32, printed string) {
				setupServer(cloud, currentIops)
				session := operation.run(cloud, operation.options)
				Expect(session).To(gexec.Exit(0))
				Expect(operation.nodeInfo()).To(HaveKeyWithValue("disk_size_gb", BeNumerically("==", 100)))
				Expect(operation.nodeInfo()).ToNot(HaveKey("disk_iops"))
				Expect(string(session.Out.Contents())).To(ContainSubstring("4 / 16GB / 100GB / " + printed))
			},
			Entry("on AWS", "AWS", iops(3000), "3000"),
			Entry("on GCP Hyperdisk Balanced with 4500 IOPS", "GCP", iops(4500), "4500"),
			Entry("on GCP PD-SSD", "GCP", nil, "-"),
			Entry("on Azure Premium SSD v2", "AZURE", iops(3000), "3000"),
			Entry("on Azure Premium SSD v1", "AZURE", nil, "-"),
		)

		DescribeTable(operation.name+" sends invalid disk-iops and shows the API's error", func(requested int) {
			setupServer("GCP", nil)
			message := "Disk IOPS are not valid"
			reject := ghttp.CombineHandlers(captureRequest, ghttp.RespondWithJSONEncoded(http.StatusBadRequest,
				map[string]interface{}{"error": map[string]interface{}{"detail": message, "status": 400}}))
			for _, path := range []string{clustersPath, clusterPath, readReplicaPath} {
				server.RouteToHandler(http.MethodPost, path, reject)
				server.RouteToHandler(http.MethodPut, path, reject)
			}
			session := operation.run("GCP", fmt.Sprintf("%s,disk-iops=%d", operation.options, requested))
			Expect(session).To(gexec.Exit(1))
			Expect(operation.nodeInfo()).To(HaveKeyWithValue("disk_iops", BeNumerically("==", requested)))
			Expect(string(session.Err.Contents())).To(ContainSubstring(message))
		},
			Entry("not a multiple of 1000", 4100),
			Entry("zero", 0),
			Entry("negative", -1000),
		)
	}

	DescribeTable("read replica commands reject disk-iops that does not fit the API field",
		func(operation func(cloud string, replica string) *gexec.Session) {
			setupServer("GCP", nil)
			session := operation("GCP", replicaInfo+",disk-iops=4294970296")
			Expect(string(session.Err.Contents())).To(ContainSubstring("disk-iops value 4294970296 is out of range"))
			Expect(requestBody).To(BeNil())
		},
		Entry("read replica create", createReplica),
		Entry("read replica update", updateReplica),
	)

	DescribeTable("help says which disks accept disk-iops",
		func(args ...string) {
			session := run(append(args, "--help")...)
			Expect(session).To(gexec.Exit(0))
			Expect(string(session.Out.Contents())).To(ContainSubstring(
				"disk-iops=<disk-iops> (AWS, GCP Hyperdisk Balanced or Azure Premium SSD v2 only)"))
		},
		Entry("cluster create", "cluster", "create"),
		Entry("cluster update", "cluster", "update"),
		Entry("read replica create", "cluster", "read-replica", "create"),
		Entry("read replica update", "cluster", "read-replica", "update"),
	)
})

func toMap(v any) map[string]interface{} {
	b, err := json.Marshal(v)
	Expect(err).ToNot(HaveOccurred())
	result := map[string]interface{}{}
	Expect(json.Unmarshal(b, &result)).To(Succeed())
	return result
}
