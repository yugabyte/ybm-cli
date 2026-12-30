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

var _ = Describe("VPC peering", func() {

	const (
		projectPath = "/api/public/v1/accounts/340af43a-8a7c-4659-9258-4876fd6a207b/projects/78d4459c-0f45-47a5-899a-45ddf43eba6e"
		ybVpcList   = `{"data":[{"spec":{"name":"yb-vpc","cloud":"AWS","region_specs":[]},"info":{"id":"yb-vpc-id","state":"ACTIVE"}}]}`
		ybVpc       = `{"data":{"spec":{"name":"yb-vpc","cloud":"AWS","region_specs":[]},"info":{"id":"yb-vpc-id","state":"ACTIVE"}}}`
	)

	jsonHeader := http.Header{"Content-Type": []string{"application/json"}}

	var (
		server          *ghttp.Server
		args            []string
		responseAccount openapi.AccountResponse
		responseProject openapi.AccountResponse
	)

	peeringJSON := func(customerVpc string) string {
		return fmt.Sprintf(`{"spec":{"internal_yugabyte_vpc_id":"yb-vpc-id","name":"p1","customer_vpc":%s},"info":{"id":"peering-id","state":"ACTIVE","yugabyte_vpc_name":"yb-vpc"}}`, customerVpc)
	}

	createArgs := func(cidr string) []string {
		return []string{"vpc", "peering", "create", "--name", "p1", "--yb-vpc-name", "yb-vpc", "--cloud-provider", "AWS",
			"--app-vpc-account-id", "123456789012", "--app-vpc-id", "vpc-app", "--app-vpc-region", "us-west-2", "--app-vpc-cidr", cidr}
	}

	appendCreateHandlers := func(customerVpc string) {
		server.AppendHandlers(
			ghttp.CombineHandlers(
				ghttp.VerifyRequest(http.MethodGet, projectPath+"/vpcs"),
				ghttp.RespondWith(http.StatusOK, ybVpcList, jsonHeader),
			),
			ghttp.CombineHandlers(
				ghttp.VerifyRequest(http.MethodGet, projectPath+"/vpcs/yb-vpc-id"),
				ghttp.RespondWith(http.StatusOK, ybVpc, jsonHeader),
			),
			ghttp.CombineHandlers(
				ghttp.VerifyRequest(http.MethodPost, projectPath+"/vpc-peerings"),
				ghttp.VerifyJSON(`{"internal_yugabyte_vpc_id":"yb-vpc-id","name":"p1","customer_vpc":`+customerVpc+`}`),
				ghttp.RespondWith(http.StatusOK, `{"data":`+peeringJSON(customerVpc)+`}`, jsonHeader),
			),
		)
	}

	BeforeEach(func() {
		args = os.Args
		os.Args = []string{}
		var err error
		server, err = newGhttpServer(responseAccount, responseProject)
		Expect(err).ToNot(HaveOccurred())
		os.Setenv("YBM_HOST", fmt.Sprintf("http://%s", server.Addr()))
		os.Setenv("YBM_APIKEY", "test-token")
	})

	Context("When creating a peering", func() {

		It("should send one CIDR in cidr and cidrs", func() {
			customerVpc := `{"external_vpc_id":"vpc-app","cloud_provider_project":"123456789012","cidr":"10.0.0.0/16","cidrs":["10.0.0.0/16"],"cloud_info":{"code":"AWS","region":"us-west-2"}}`
			appendCreateHandlers(customerVpc)
			cmd := exec.Command(compiledCLIPath, createArgs("10.0.0.0/16")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`p1        AWS        vpc-app                   10.0.0.0/16             yb-vpc`))
			session.Kill()
		})

		It("should reject a list when the VPC_PEERING_UPDATE feature flag is disabled", func() {
			os.Unsetenv("YBM_FF_VPC_PEERING_UPDATE")
			cmd := exec.Command(compiledCLIPath, createArgs("10.0.0.0/16,10.1.0.0/16")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`app-vpc-cidr with more than one CIDR is currently not supported`))
			Expect(server.ReceivedRequests()).Should(BeEmpty())
			session.Kill()
		})

		It("should send a comma-separated list in cidrs", func() {
			os.Setenv("YBM_FF_VPC_PEERING_UPDATE", "true")
			defer os.Unsetenv("YBM_FF_VPC_PEERING_UPDATE")
			customerVpc := `{"external_vpc_id":"vpc-app","cloud_provider_project":"123456789012","cidrs":["10.0.0.0/16","10.1.0.0/16"],"cloud_info":{"code":"AWS","region":"us-west-2"}}`
			appendCreateHandlers(customerVpc)
			cmd := exec.Command(compiledCLIPath, createArgs("10.0.0.0/16, 10.1.0.0/16")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`10.0.0.0/16,10.1.0.0/16`))
			session.Kill()
		})

		It("should reject a bad CIDR in the list", func() {
			cmd := exec.Command(compiledCLIPath, createArgs("10.0.0.0/16,10.1.0.0")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`10.1.0.0 is not a valid CIDR`))
			session.Kill()
		})

		It("should reject an empty item in the list", func() {
			cmd := exec.Command(compiledCLIPath, createArgs("10.0.0.0/16,")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`app-vpc-cidr has an empty item`))
			session.Kill()
		})
	})

	Context("When listing peerings", func() {

		It("should show all CIDRs, or cidr when the server sends no cidrs", func() {
			many := `{"external_vpc_id":"vpc-a","cloud_provider_project":"1","cidr":"10.0.0.0/16","cidrs":["10.0.0.0/16","10.1.0.0/16"],"cloud_info":{"code":"AWS"}}`
			one := `{"external_vpc_id":"vpc-b","cloud_provider_project":"1","cidr":"10.2.0.0/16","cloud_info":{"code":"AWS"}}`
			server.AppendHandlers(
				ghttp.CombineHandlers(
					ghttp.VerifyRequest(http.MethodGet, projectPath+"/vpc-peerings"),
					ghttp.RespondWith(http.StatusOK, `{"data":[`+peeringJSON(many)+`,`+peeringJSON(one)+`]}`, jsonHeader),
				),
			)
			cmd := exec.Command(compiledCLIPath, "vpc", "peering", "list")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(
				`Name      Provider   Application VPC ID/Name   Application VPC CIDRs     YugabyteDB VPC Name   Status
p1        AWS        vpc-a                     10.0.0.0/16,10.1.0.0/16   yb-vpc                ACTIVE
p1        AWS        vpc-b                     10.2.0.0/16               yb-vpc                ACTIVE`))
			session.Kill()
		})
	})

	Context("When updating a peering and the VPC_PEERING_UPDATE feature flag is disabled", func() {
		It("should not have the update command", func() {
			os.Unsetenv("YBM_FF_VPC_PEERING_UPDATE")
			cmd := exec.Command(compiledCLIPath, "vpc", "peering", "update", "--name", "p1", "--app-vpc-cidr", "10.0.0.0/16")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`unknown flag: --name`))
			Expect(server.ReceivedRequests()).To(BeEmpty())
			session.Kill()
		})
	})

	Context("When updating a peering", func() {

		BeforeEach(func() {
			os.Setenv("YBM_FF_VPC_PEERING_UPDATE", "true")
		})

		AfterEach(func() {
			os.Unsetenv("YBM_FF_VPC_PEERING_UPDATE")
		})

		updateArgs := func(cidr string) []string {
			return []string{"vpc", "peering", "update", "--name", "p1", "--app-vpc-cidr", cidr}
		}

		listHandler := func() http.HandlerFunc {
			current := `{"external_vpc_id":"vpc-app","cloud_provider_project":"123456789012","cidr":"10.0.0.0/16","cidrs":["10.0.0.0/16"],"cloud_info":{"code":"AWS","region":"us-west-2"}}`
			return ghttp.CombineHandlers(
				ghttp.VerifyRequest(http.MethodGet, projectPath+"/vpc-peerings"),
				ghttp.RespondWith(http.StatusOK, `{"data":[`+peeringJSON(current)+`]}`, jsonHeader),
			)
		}

		It("should send the full list in cidrs", func() {
			updated := `{"external_vpc_id":"vpc-app","cloud_provider_project":"123456789012","cidr":"10.0.0.0/16","cidrs":["10.0.0.0/16","10.2.0.0/16"],"cloud_info":{"code":"AWS","region":"us-west-2"}}`
			server.AppendHandlers(
				listHandler(),
				ghttp.CombineHandlers(
					ghttp.VerifyRequest(http.MethodPatch, projectPath+"/vpc-peerings/peering-id"),
					ghttp.VerifyJSON(`{"customer_vpc":{"cidrs":["10.0.0.0/16","10.2.0.0/16"]}}`),
					ghttp.RespondWith(http.StatusOK, `{"data":`+peeringJSON(updated)+`}`, jsonHeader),
				),
			)
			cmd := exec.Command(compiledCLIPath, updateArgs("10.0.0.0/16, 10.2.0.0/16")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Out).Should(gbytes.Say(`The VPC peering p1 is being updated`))
			Expect(session.Out).Should(gbytes.Say(`10.0.0.0/16,10.2.0.0/16`))
			Expect(session.ExitCode()).To(Equal(0))
			session.Kill()
		})

		It("should show the API error, for example when the peering is busy", func() {
			server.AppendHandlers(
				listHandler(),
				ghttp.CombineHandlers(
					ghttp.VerifyRequest(http.MethodPatch, projectPath+"/vpc-peerings/peering-id"),
					ghttp.RespondWith(http.StatusConflict, `{"error":{"detail":"The VPC peering p1 is being updated","status":409}}`, jsonHeader),
				),
			)
			cmd := exec.Command(compiledCLIPath, updateArgs("10.0.0.0/16")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`The VPC peering p1 is being updated`))
			Expect(session.ExitCode()).NotTo(Equal(0))
			session.Kill()
		})

		It("should fail when the peering does not exist", func() {
			server.AppendHandlers(listHandler())
			cmd := exec.Command(compiledCLIPath, "vpc", "peering", "update", "--name", "nope", "--app-vpc-cidr", "10.0.0.0/16")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`Unable to find VpcPeering nope`))
			session.Kill()
		})

		It("should reject a bad CIDR before calling the API", func() {
			cmd := exec.Command(compiledCLIPath, updateArgs("10.0.0.0/16,10.2.0.0")...)
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`10.2.0.0 is not a valid CIDR`))
			Expect(server.ReceivedRequests()).To(BeEmpty())
			session.Kill()
		})

		It("should require app-vpc-cidr", func() {
			cmd := exec.Command(compiledCLIPath, "vpc", "peering", "update", "--name", "p1")
			session, err := gexec.Start(cmd, GinkgoWriter, GinkgoWriter)
			Expect(err).NotTo(HaveOccurred())
			session.Wait(2)
			Expect(session.Err).Should(gbytes.Say(`required flag\(s\) "app-vpc-cidr" not set`))
			session.Kill()
		})
	})

	AfterEach(func() {
		os.Args = args
		server.Close()
	})

})
