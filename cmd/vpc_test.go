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
	"fmt"
	"net/http"
	"os"
	"os/exec"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"github.com/onsi/gomega/gexec"
	"github.com/onsi/gomega/ghttp"
	openapi "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

var _ = Describe("VPC", func() {

	var (
		server          *ghttp.Server
		statusCode      int
		args            []string
		responseAccount openapi.AccountResponse
		responseProject openapi.AccountResponse
		responseVPC     openapi.SingleTenantVpcListResponse
	)

	const vpcsPath = "/api/public/v1/accounts/340af43a-8a7c-4659-9258-4876fd6a207b/projects/78d4459c-0f45-47a5-899a-45ddf43eba6e/vpcs"

	BeforeEach(func() {
		args = os.Args
		os.Args = []string{}
		var err error
		server, err = newGhttpServer(responseAccount, responseProject)
		Expect(err).ToNot(HaveOccurred())
		os.Setenv("YBM_HOST", fmt.Sprintf("http://%s", server.Addr()))
		os.Setenv("YBM_APIKEY", "test-token")
	})

	Context("When running with a valid Api token", func() {

		It("should return list of vpc and trim more than one regions", func() {
			statusCode = 200
			err := loadJson("./test/fixtures/vpc-gcp-global.json", &responseVPC)
			Expect(err).ToNot(HaveOccurred())
			server.AppendHandlers(
				ghttp.CombineHandlers(
					ghttp.VerifyRequest(http.MethodGet, "/api/public/v1/accounts/340af43a-8a7c-4659-9258-4876fd6a207b/projects/78d4459c-0f45-47a5-899a-45ddf43eba6e/vpcs"),
					ghttp.RespondWithJSONEncodedPtr(&statusCode, responseVPC),
				),
			)
			cmd := exec.Command(compiledCLIPath, "vpc", "list")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(
				`Name            State     Provider   Region\[CIDR\]                  Peerings   Clusters
gwenn-gcp-jp3   ACTIVE    GCP        us-west1\[10.10.64.0/22\],\+27   0          0
gwenn-jp3       ACTIVE    AWS        ap-northeast-3\[10.7.0.0/24\]   0          0`))
			session.Kill()
		})

	})

	Context("When listing VPCs with chosen zones", func() {
		BeforeEach(func() {
			statusCode = 200
			err := loadJson("./test/fixtures/vpc-aws-zone-ids.json", &responseVPC)
			Expect(err).ToNot(HaveOccurred())
			server.AppendHandlers(
				ghttp.CombineHandlers(
					ghttp.VerifyRequest(http.MethodGet, vpcsPath),
					ghttp.RespondWithJSONEncodedPtr(&statusCode, responseVPC),
				),
			)
		})

		It("should show the zones with the Zones field", func() {
			cmd := exec.Command(compiledCLIPath, "vpc", "list", "-o", "table {{.Name}}\t{{.Zones}}")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`Name       Zones
aws-zids   use1-az4\(us-east-1a\),use1-az1\(us-east-1b\)
aws-auto   \n`))
			session.Kill()
		})

		It("should not change the default table", func() {
			cmd := exec.Command(compiledCLIPath, "vpc", "list")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`Name       State     Provider   Region\[CIDR\]             Peerings   Clusters
aws-zids   ACTIVE    AWS        us-east-1\[10.9.0.0/24\]   0          0
aws-auto   ACTIVE    AWS        us-west-2\[10.8.0.0/24\]   0          0`))
			session.Kill()
		})

		It("should include the zones in json output", func() {
			cmd := exec.Command(compiledCLIPath, "vpc", "list", "-o", "json")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`"zones":\[{"zone_id":"use1-az4","zone_name":"us-east-1a"},{"zone_id":"use1-az1","zone_name":"us-east-1b"}\]`))
			session.Kill()
		})
	})

	Context("When creating an AWS VPC with zone IDs", func() {

		Context("and the AWS_VPC_ZONE_IDS feature flag is disabled", func() {
			It("should not recognize the zone-ids flag", func() {
				cmd := exec.Command(compiledCLIPath, "vpc", "create", "--name", "aws-zids", "--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24", "--zone-ids", "use1-az1")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Err).Should(gbytes.Say("unknown flag: --zone-ids"))
				Expect(server.ReceivedRequests()).To(BeEmpty())
				session.Kill()
			})
		})

		Context("and the AWS_VPC_ZONE_IDS feature flag is enabled", func() {
			var responseVPCCreate openapi.SingleTenantVpcResponse

			BeforeEach(func() {
				os.Setenv("YBM_FF_AWS_VPC_ZONE_IDS", "true")
				statusCode = 200
				err := loadJson("./test/fixtures/vpc-aws-zone-ids.json", &responseVPC)
				Expect(err).ToNot(HaveOccurred())
				responseVPCCreate = *openapi.NewSingleTenantVpcResponse()
				responseVPCCreate.SetData(responseVPC.GetData()[0])
			})

			It("should send the zone IDs in the order given", func() {
				server.AppendHandlers(
					ghttp.CombineHandlers(
						ghttp.VerifyRequest(http.MethodPost, vpcsPath),
						ghttp.VerifyJSON(`{"spec":{"name":"aws-zids","cloud":"AWS","region_specs":[{"region":"us-east-1","cidr":"10.9.0.0/24","zone_ids":["use1-az4","use1-az1"]}]}}`),
						ghttp.RespondWithJSONEncodedPtr(&statusCode, responseVPCCreate),
					),
				)
				cmd := exec.Command(compiledCLIPath, "vpc", "create", "--name", "aws-zids", "--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24", "--zone-ids", "use1-az4,use1-az1")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Out).Should(gbytes.Say("The VPC aws-zids is being created"))
				Expect(session.Out).Should(gbytes.Say(`aws-zids   ACTIVE    AWS        us-east-1\[10.9.0.0/24\]`))
				session.Kill()
			})

			It("should not send zone_ids when the flag is not set", func() {
				server.AppendHandlers(
					ghttp.CombineHandlers(
						ghttp.VerifyRequest(http.MethodPost, vpcsPath),
						ghttp.VerifyJSON(`{"spec":{"name":"aws-zids","cloud":"AWS","region_specs":[{"region":"us-east-1","cidr":"10.9.0.0/24"}]}}`),
						ghttp.RespondWithJSONEncodedPtr(&statusCode, responseVPCCreate),
					),
				)
				cmd := exec.Command(compiledCLIPath, "vpc", "create", "--name", "aws-zids", "--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Out).Should(gbytes.Say("The VPC aws-zids is being created"))
				session.Kill()
			})

			DescribeTable("should reject invalid zone-ids before calling the API",
				func(expectedErr string, createArgs ...string) {
					cmd := exec.Command(compiledCLIPath, append([]string{"vpc", "create", "--name", "aws-zids"}, createArgs...)...)
					session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
					Expect(err).NotTo(HaveOccurred())
					session.Wait(2)
					Expect(session.Err).Should(gbytes.Say(expectedErr))
					Expect(session.ExitCode()).To(Equal(1))
					Expect(server.ReceivedRequests()).To(BeEmpty())
					session.Kill()
				},
				Entry("for a cloud other than AWS", "zone-ids is only supported for AWS",
					"--cloud-provider", "GCP", "--region", "us-west1", "--cidr", "10.9.0.0/24", "--zone-ids", "use1-az1"),
				Entry("for more than one region", "zone-ids requires exactly one region",
					"--cloud-provider", "AWS", "--region", "us-east-1,us-west-2", "--cidr", "10.9.0.0/24,10.8.0.0/24", "--zone-ids", "use1-az1"),
				Entry("for an empty list", "zone-ids must not be empty",
					"--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24", "--zone-ids="),
				Entry("for a zone name instead of a zone ID", `us-east-1a.{0,2} is not a valid availability zone ID`,
					"--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24", "--zone-ids", "use1-az1,us-east-1a"),
				Entry("for a repeated zone ID", "Zone IDs must be unique",
					"--cloud-provider", "AWS", "--region", "us-east-1", "--cidr", "10.9.0.0/24", "--zone-ids", "use1-az1,use1-az1"),
			)
		})
	})

	Context("When listing the zone IDs for an AWS VPC", func() {
		const zoneIdsPath = vpcsPath + "/aws/regions/us-east-1/zone-ids"

		Context("and the AWS_VPC_ZONE_IDS feature flag is disabled", func() {
			It("should not show the zone-ids command", func() {
				cmd := exec.Command(compiledCLIPath, "vpc", "--help")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Out).ShouldNot(gbytes.Say("zone-ids"))
				session.Kill()
			})
		})

		Context("and the AWS_VPC_ZONE_IDS feature flag is enabled", func() {
			var responseZoneIds openapi.AwsVpcZoneIdsResponse

			BeforeEach(func() {
				os.Setenv("YBM_FF_AWS_VPC_ZONE_IDS", "true")
				statusCode = 200
				err := loadJson("./test/fixtures/vpc-aws-zone-ids-list.json", &responseZoneIds)
				Expect(err).ToNot(HaveOccurred())
			})

			It("should list the zones in the server's order with the max zones", func() {
				server.AppendHandlers(
					ghttp.CombineHandlers(
						ghttp.VerifyRequest(http.MethodGet, zoneIdsPath),
						ghttp.RespondWithJSONEncodedPtr(&statusCode, responseZoneIds),
					),
				)
				cmd := exec.Command(compiledCLIPath, "vpc", "zone-ids", "list", "--region", "us-east-1")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Out).Should(gbytes.Say(`Max zones per VPC: 3

Zone ID    Zone Name
use1-az1   us-east-1b
use1-az2   us-east-1c
use1-az4   us-east-1a`))
				session.Kill()
			})

			It("should include the max zones in json output", func() {
				server.AppendHandlers(
					ghttp.CombineHandlers(
						ghttp.VerifyRequest(http.MethodGet, zoneIdsPath),
						ghttp.RespondWithJSONEncodedPtr(&statusCode, responseZoneIds),
					),
				)
				cmd := exec.Command(compiledCLIPath, "vpc", "zone-ids", "list", "--region", "us-east-1", "-o", "json")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Out).Should(gbytes.Say(`{"max_zones":3,"zones":\[{"zone_id":"use1-az1","zone_name":"us-east-1b"},{"zone_id":"use1-az2","zone_name":"us-east-1c"},{"zone_id":"use1-az4","zone_name":"us-east-1a"}\]}`))
				session.Kill()
			})

			It("should show the API error", func() {
				server.AppendHandlers(
					ghttp.CombineHandlers(
						ghttp.VerifyRequest(http.MethodGet, zoneIdsPath),
						ghttp.RespondWithJSONEncoded(400, map[string]interface{}{
							"error": map[string]interface{}{
								"detail": "Availability zone ID selection is not enabled for this account.",
								"status": 400,
							},
						}),
					),
				)
				cmd := exec.Command(compiledCLIPath, "vpc", "zone-ids", "list", "--region", "us-east-1")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Err).Should(gbytes.Say("Availability zone ID selection is not enabled for this account."))
				Expect(session.ExitCode()).To(Equal(1))
				session.Kill()
			})

			It("should require the region", func() {
				cmd := exec.Command(compiledCLIPath, "vpc", "zone-ids", "list")
				session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
				Expect(err).NotTo(HaveOccurred())
				session.Wait(2)
				Expect(session.Err).Should(gbytes.Say(`Error: required flag\(s\) "region" not set`))
				session.Kill()
			})
		})
	})

	AfterEach(func() {
		os.Args = args
		server.Close()
		os.Unsetenv("YBM_FF_AWS_VPC_ZONE_IDS")
	})

})
