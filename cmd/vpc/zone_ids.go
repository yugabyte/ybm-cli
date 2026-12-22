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

package vpc

import (
	"os"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	ybmAuthClient "github.com/yugabyte/ybm-cli/internal/client"
	"github.com/yugabyte/ybm-cli/internal/formatter"
)

var vpcZoneIdsCmd = &cobra.Command{
	Use:   "zone-ids",
	Short: "Manage availability zone IDs for AWS VPCs",
	Long:  "Manage the availability zone IDs that can be chosen for dedicated AWS VPCs in YugabyteDB Aeon",
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

var listVpcZoneIdsCmd = &cobra.Command{
	Use:   "list",
	Short: "List the availability zone IDs that can be chosen for an AWS VPC",
	Long:  "List the availability zone IDs that can be chosen, with --zone-ids, when creating a dedicated AWS VPC in a region. Each zone is shown as its zone ID and its zone name in YugabyteDB Aeon's AWS account.",
	Run: func(cmd *cobra.Command, args []string) {
		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")

		region, _ := cmd.Flags().GetString("region")
		resp, r, err := authApi.ListAwsVpcZoneIds(region).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		zoneIdsCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVpcZoneIdsFormat(viper.GetString("output")),
		}
		formatter.VpcZoneIdsWrite(zoneIdsCtx, resp.GetData())
	},
}

func init() {
	vpcZoneIdsCmd.AddCommand(listVpcZoneIdsCmd)
	listVpcZoneIdsCmd.Flags().String("region", "", "[REQUIRED] AWS region, for example us-east-1.")
	listVpcZoneIdsCmd.MarkFlagRequired("region")
}
