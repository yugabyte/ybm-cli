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

package formatter_test

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/yugabyte/ybm-cli/internal/formatter"
	ybmclient "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

var _ = Describe("VPC zone IDs formatter", func() {
	var data ybmclient.AwsVpcZoneIdsData

	BeforeEach(func() {
		data = *ybmclient.NewAwsVpcZoneIdsData([]ybmclient.AvailabilityZoneMapping{
			*ybmclient.NewAvailabilityZoneMapping("use1-az4", "us-east-1a"),
			*ybmclient.NewAvailabilityZoneMapping("use1-az1", "us-east-1c"),
		}, 2)
	})

	write := func(format string) string {
		output := &bytes.Buffer{}
		ctx := formatter.Context{Output: output, Format: formatter.NewVpcZoneIdsFormat(format)}
		Expect(formatter.VpcZoneIdsWrite(ctx, data)).To(Succeed())
		return output.String()
	}

	It("should list the zones in the server's order", func() {
		Expect(write("table")).To(ContainSubstring("Zone ID    Zone Name\nuse1-az4   us-east-1a\nuse1-az1   us-east-1c\n"))
	})

	It("should show the max zones above the table", func() {
		Expect(write("table")).To(HavePrefix("Max zones per VPC: 2\n\nZone ID"))
	})

	It("should write the whole object for json output", func() {
		Expect(write("json")).To(Equal(`{"max_zones":2,"zones":[{"zone_id":"use1-az4","zone_name":"us-east-1a"},{"zone_id":"use1-az1","zone_name":"us-east-1c"}]}` + "\n"))
	})

	It("should write each zone for a custom json format", func() {
		Expect(write("{{json .}}")).To(Equal(`{"zone_id":"use1-az4","zone_name":"us-east-1a"}` + "\n" + `{"zone_id":"use1-az1","zone_name":"us-east-1c"}` + "\n"))
	})
})
