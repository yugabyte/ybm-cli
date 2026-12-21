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
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/yugabyte/ybm-cli/cmd/util"
	"github.com/yugabyte/ybm-cli/cmd/vpc/peering"
	ybmAuthClient "github.com/yugabyte/ybm-cli/internal/client"
	"github.com/yugabyte/ybm-cli/internal/formatter"
	ybmclient "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

var VPCCmd = &cobra.Command{
	Use:   "vpc",
	Short: "Manage VPCs",
	Long:  "Manage VPCs",
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

// vpcCmd represents the vpc command
var listVpcCmd = &cobra.Command{
	Use:   "list",
	Short: "List VPCs in YugabyteDB Aeon",
	Long:  "List VPCs in YugabyteDB Aeon",
	Run: func(cmd *cobra.Command, args []string) {
		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")
		vpcName, _ := cmd.Flags().GetString("name")

		vpcListRequest := authApi.ListSingleTenantVpcsByName(vpcName)

		resp, r, err := vpcListRequest.Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		// response from `ListClusters`: ClusterListResponse
		vpcCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVPCFormat(viper.GetString("output")),
		}

		formatter.VPCWrite(vpcCtx, resp.GetData())
	},
}

// TODO: make list VPC not show the IP ranges and other details and build a describe for showing that.

var createRegions []string
var createCidrs []string
var createZoneIds []string
var createVpcCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a VPC in YugabyteDB Aeon",
	Long:  "Create a VPC in YugabyteDB Aeon",
	Run: func(cmd *cobra.Command, args []string) {
		vpcName, _ := cmd.Flags().GetString("name")
		cloud, _ := cmd.Flags().GetString("cloud-provider")
		globalCidrRange, _ := cmd.Flags().GetString("global-cidr")

		// Validations
		if cloud != "AZURE" {
			if !cmd.Flags().Changed("global-cidr") && !cmd.Flags().Changed("cidr") {
				logrus.Fatal("Either global-cidr or cidr must be specified")
			}

			// global CIDR only works with GCP
			if cloud != "GCP" && cmd.Flags().Changed("global-cidr") {
				logrus.Fatal("global-cidr is only supported for GCP")
			}

			if len(createRegions) != len(createCidrs) {
				logrus.Fatal("Number of regions and cidrs must be equal")
			}
		} else {
			// If the cloud is Azure and the FF is off, then the customer must NOT specify a CIDR
			if cloud == "AZURE" && !util.IsFeatureFlagEnabled(util.AZURE_CIDR_ALLOWED) {
				if cmd.Flags().Changed("cidr") {
					logrus.Fatal("cidr is auto-assigned for Azure. Please remove the cidr flag")
				}
			}

			if cmd.Flags().Changed("global-cidr") {
				logrus.Fatal("global-cidr is not supported for Azure")
			}
		}

		if cmd.Flags().Changed("zone-ids") {
			if cloud != "AWS" {
				logrus.Fatal("zone-ids is only supported for AWS")
			}
			if len(createRegions) != 1 {
				logrus.Fatal("zone-ids requires exactly one region")
			}
			if len(createZoneIds) == 0 {
				logrus.Fatal("zone-ids must not be empty")
			}
			zoneIdSet := map[string]bool{}
			for _, zoneId := range createZoneIds {
				if err := util.ValidateAwsZoneId(zoneId); err != nil {
					logrus.Fatal(err)
				}
				if zoneIdSet[zoneId] {
					logrus.Fatal("Zone IDs must be unique")
				}
				zoneIdSet[zoneId] = true
			}
		}

		// If non-global CIDR, validate that there are different regions specified
		regionMap := map[string]int{}
		vpcRegionSpec := []ybmclient.VpcRegionSpec{}

		if !cmd.Flags().Changed("global-cidr") {
			for index, region := range createRegions {
				spec := *ybmclient.NewVpcRegionSpecWithDefaults()
				regionMap[region] = index
				spec.SetRegion(region)

				// CIDR might not be specified for Azure
				var cidr string
				if len(createCidrs) != 0 {
					cidr = createCidrs[index]
					if valid, err := util.ValidateCIDR(cidr); !valid {
						logrus.Fatal(err)
					}
					spec.SetCidr(cidr)
				}
				if cmd.Flags().Changed("zone-ids") {
					spec.SetZoneIds(createZoneIds)
				}
				vpcRegionSpec = append(vpcRegionSpec, spec)
			}
			if len(regionMap) != len(createRegions) {
				logrus.Fatal("Regions must be unique")
			}
		}

		vpcSpec := *ybmclient.NewSingleTenantVpcSpec(vpcName, ybmclient.CloudEnum(cloud), vpcRegionSpec)
		if cmd.Flags().Changed("global-cidr") {
			if valid, err := util.ValidateCIDR(globalCidrRange); !valid {
				logrus.Fatal(err)
			}
			vpcSpec.SetParentCidr(globalCidrRange)
		}
		vpcRequest := *ybmclient.NewSingleTenantVpcRequest(vpcSpec)

		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")
		resp, r, err := authApi.CreateVpc().SingleTenantVpcRequest(vpcRequest).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		vpcID := resp.Data.GetInfo().Id
		vpcData := []ybmclient.SingleTenantVpcDataResponse{resp.GetData()}

		msg := fmt.Sprintf("The VPC %s is being created", formatter.Colorize(vpcName, formatter.GREEN_COLOR))

		if viper.GetBool("wait") {
			returnStatus, err := authApi.WaitForTaskCompletion(vpcID, "", ybmclient.TASKTYPEENUM_CREATE_VPC, []string{"FAILED", "SUCCEEDED"}, msg)
			if err != nil {
				logrus.Fatalf("error when getting task status: %s", err)
			}
			if returnStatus != "SUCCEEDED" {
				logrus.Fatalf("Operation failed with error: %s", returnStatus)
			}
			fmt.Printf("The VPC %s has been created\n", formatter.Colorize(vpcName, formatter.GREEN_COLOR))

			vpcListRequest := authApi.ListSingleTenantVpcsByName(vpcName)
			respC, r, err := vpcListRequest.Execute()
			if err != nil {
				logrus.Debugf("Full HTTP response: %v", r)
				logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
			}
			vpcData = respC.GetData()
		} else {
			fmt.Println(msg)
		}
		vpcCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVPCFormat(viper.GetString("output")),
		}
		formatter.VPCWrite(vpcCtx, vpcData)

	},
}

var deleteVpcCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a VPC in YugabyteDB Aeon",
	Long:  "Delete a VPC in YugabyteDB Aeon",
	PreRun: func(cmd *cobra.Command, args []string) {
		viper.BindPFlag("force", cmd.Flags().Lookup("force"))
		vpcName, _ := cmd.Flags().GetString("name")
		err := util.ConfirmCommand(fmt.Sprintf("Are you sure you want to delete %s: %s", "vpc", vpcName), viper.GetBool("force"))
		if err != nil {
			logrus.Fatal(err)
		}
	},
	Run: func(cmd *cobra.Command, args []string) {
		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")
		vpcName, _ := cmd.Flags().GetString("name")
		if vpcName == "" {
			logrus.Fatal("name field is required")
		}
		vpcId, err := authApi.GetVpcIdByName(vpcName)
		if err != nil {
			logrus.Fatalf("could not fetch VPC ID: %s", err.Error())
		}
		r, err := authApi.DeleteVpc(vpcId).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		msg := fmt.Sprintf("The VPC %s is being deleted", formatter.Colorize(vpcName, formatter.GREEN_COLOR))

		if viper.GetBool("wait") {
			returnStatus, err := authApi.WaitForTaskCompletion(vpcId, "", ybmclient.TASKTYPEENUM_DELETE_VPC, []string{"FAILED", "SUCCEEDED"}, msg)
			if err != nil {
				logrus.Fatalf("error when getting task status: %s", err)
			}
			if returnStatus != "SUCCEEDED" {
				logrus.Fatalf("Operation failed with error: %s", returnStatus)
			}
			fmt.Printf("The VPC %s has been deleted\n", formatter.Colorize(vpcName, formatter.GREEN_COLOR))
			return
		}
		fmt.Println(msg)
	},
}

func init() {
	VPCCmd.AddCommand(peering.VPCPeeringCmd)

	VPCCmd.AddCommand(listVpcCmd)
	listVpcCmd.Flags().String("name", "", "[OPTIONAL] Name for the VPC.")

	VPCCmd.AddCommand(createVpcCmd)
	createVpcCmd.Flags().SortFlags = false
	createVpcCmd.Flags().String("name", "", "[REQUIRED] Name for the VPC.")
	createVpcCmd.MarkFlagRequired("name")
	createVpcCmd.Flags().String("cloud-provider", "", "[REQUIRED] Cloud provider for the VPC: AWS, AZURE or GCP.")
	createVpcCmd.MarkFlagRequired("cloud-provider")
	createVpcCmd.Flags().String("global-cidr", "", "[OPTIONAL] Global CIDR for the VPC.")
	createVpcCmd.Flags().StringSliceVar(&createRegions, "region", []string{}, "[OPTIONAL] Region of the VPC.")
	createVpcCmd.Flags().StringSliceVar(&createCidrs, "cidr", []string{}, "[OPTIONAL] CIDR of the VPC.")
	if util.IsFeatureFlagEnabled(util.AWS_VPC_ZONE_IDS) {
		createVpcCmd.Flags().StringSliceVar(&createZoneIds, "zone-ids", []string{}, "[OPTIONAL] AWS only. Availability zone IDs for the VPC's subnets, for example use1-az1,use1-az4. Run 'ybm vpc zone-ids list' to see the choices.")
	}
	createVpcCmd.MarkFlagsMutuallyExclusive("global-cidr", "cidr")

	util.AddCommandIfFeatureFlag(VPCCmd, vpcZoneIdsCmd, util.AWS_VPC_ZONE_IDS)

	VPCCmd.AddCommand(deleteVpcCmd)
	deleteVpcCmd.Flags().String("name", "", "[REQUIRED] Name for the VPC.")
	deleteVpcCmd.MarkFlagRequired("name")
	deleteVpcCmd.Flags().BoolP("force", "f", false, "Bypass the prompt for non-interactive usage")
}
