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

package peering

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/yugabyte/ybm-cli/cmd/util"
	ybmAuthClient "github.com/yugabyte/ybm-cli/internal/client"
	"github.com/yugabyte/ybm-cli/internal/formatter"
	ybmclient "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

var VPCPeeringCmd = &cobra.Command{
	Use:   "peering",
	Short: "Manage VPC Peerings",
	Long:  "Manage VPC Peerings",
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

func findVpcPeering(vpcPeerings []ybmclient.VpcPeeringData, name string) (ybmclient.VpcPeeringData, error) {
	for _, vpcPeering := range vpcPeerings {
		if vpcPeering.Spec.Name == name {
			return vpcPeering, nil
		}
	}
	return ybmclient.VpcPeeringData{}, errors.New("Unable to find VpcPeering " + name)
}

// parseAppVpcCidrs splits a comma-separated list of CIDRs and validates each one. More than one
// CIDR needs the VPC_PEERING_UPDATE feature flag.
func parseAppVpcCidrs(value string) ([]string, error) {
	cidrs := []string{}
	for _, cidr := range strings.Split(value, ",") {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			return nil, fmt.Errorf("app-vpc-cidr has an empty item: %q", value)
		}
		if valid, err := util.ValidateCIDR(cidr); !valid {
			return nil, err
		}
		cidrs = append(cidrs, cidr)
	}
	if len(cidrs) > 1 && !util.IsFeatureFlagEnabled(util.VPC_PEERING_UPDATE) {
		return nil, errors.New("app-vpc-cidr with more than one CIDR is currently not supported")
	}
	return cidrs, nil
}

// setAppVpcCidrs always sends all CIDRs in cidrs. One CIDR also goes in cidr, so that servers
// without cidrs still accept it.
func setAppVpcCidrs(spec *ybmclient.CustomerVpcSpec, cidrs []string) {
	spec.SetCidrs(cidrs)
	if len(cidrs) == 1 {
		spec.SetCidr(cidrs[0])
	}
}

var listVpcPeeringCmd = &cobra.Command{
	Use:   "list",
	Short: "List VPC peerings",
	Long:  "List VPC peerings in YugabyteDB Aeon",
	Run: func(cmd *cobra.Command, args []string) {
		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")

		resp, r, err := authApi.ListVpcPeerings().Execute()
		if err != nil {
			logrus.Errorf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		vpcPeeringCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVPCPeeringFormat(viper.GetString("output")),
		}

		// if user filters by name, add it to the request
		vpcPeeringName, _ := cmd.Flags().GetString("name")
		if vpcPeeringName != "" {
			vpcPeering, findErr := findVpcPeering(resp.Data, vpcPeeringName)
			if findErr != nil {
				logrus.Fatalf("Error: %s\n", findErr)
			}
			formatter.VPCPeeringWrite(vpcPeeringCtx, []ybmclient.VpcPeeringData{vpcPeering})
			return
		}

		formatter.VPCPeeringWrite(vpcPeeringCtx, resp.GetData())
	},
}

var createVpcPeeringCmd = &cobra.Command{
	Use:   "create",
	Short: "Create VPC peering",
	Long:  "Create VPC peering in YugabyteDB Aeon",
	Run: func(cmd *cobra.Command, args []string) {
		vpcPeeringName, _ := cmd.Flags().GetString("name")
		ybVpcName, _ := cmd.Flags().GetString("yb-vpc-name")
		appCloud, _ := cmd.Flags().GetString("cloud-provider")

		var applicationVPCSpec *ybmclient.CustomerVpcSpec

		// Validating and keeping the flow similar to the UI flow
		if appCloud == "AWS" {
			appAccountID, _ := cmd.Flags().GetString("app-vpc-account-id")
			if appAccountID == "" {
				logrus.Fatal("Could not create VPC peering: app-vpc-account-id is required for AWS.")
				return
			}
			appVpcID, _ := cmd.Flags().GetString("app-vpc-id")
			if appVpcID == "" {
				logrus.Fatal("Could not create VPC peering: app-vpc-id is required for AWS.")
				return
			}
			appVpcRegion, _ := cmd.Flags().GetString("app-vpc-region")
			if appVpcRegion == "" {
				logrus.Fatal("Could not create VPC peering: app-vpc-region is required for AWS.")
				return
			}

			appVpcCidr, _ := cmd.Flags().GetString("app-vpc-cidr")
			if appVpcCidr == "" {
				logrus.Fatal("Could not create VPC peering: app-vpc-cidr is required for AWS.")
				return
			}
			appVpcCidrs, err := parseAppVpcCidrs(appVpcCidr)
			if err != nil {
				logrus.Fatal(err)
			}
			applicationVPCSpec = ybmclient.NewCustomerVpcSpec(appVpcID, appAccountID, *ybmclient.NewVpcCloudInfo(ybmclient.CloudEnum(appCloud)))
			applicationVPCSpec.CloudInfo.SetRegion(appVpcRegion)
			setAppVpcCidrs(applicationVPCSpec, appVpcCidrs)

		} else if appCloud == "GCP" {
			appProjectID, _ := cmd.Flags().GetString("app-vpc-project-id")
			if appProjectID == "" {
				logrus.Fatalf("Could not create VPC peering: app-vpc-project-id is required for GCP.")
			}
			appVpcName, _ := cmd.Flags().GetString("app-vpc-name")
			if appVpcName == "" {
				logrus.Fatalf("Could not create VPC peering: app-vpc-name is required for GCP.")
			}

			applicationVPCSpec = ybmclient.NewCustomerVpcSpec(appVpcName, appProjectID, *ybmclient.NewVpcCloudInfo(ybmclient.CloudEnum(appCloud)))

			// app vpc cidr is optional for GCP
			appVpcCidr, _ := cmd.Flags().GetString("app-vpc-cidr")
			if appVpcCidr != "" {
				appVpcCidrs, err := parseAppVpcCidrs(appVpcCidr)
				if err != nil {
					logrus.Fatal(err)
				}
				setAppVpcCidrs(applicationVPCSpec, appVpcCidrs)
			}

		} else {
			logrus.Fatal("Could not create VPC peering: The cloud provider must be either GCP or AWS.")
		}

		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")

		ybVpcId, err := authApi.GetVpcIdByName(ybVpcName)
		if err != nil {
			logrus.Fatalf("Unable to find VPC with name %v. Error: %v", ybVpcName, err)
		}

		ybVpcResp, resp, err := authApi.GetSingleTenantVpc(ybVpcId).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", resp)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		ybVpcCloud := string(ybVpcResp.Data.Spec.GetCloud())

		if appCloud != ybVpcCloud {
			logrus.Error("The Yugabyte DB VPC and application VPC must be in the same cloud.")
			return
		}

		vpcPeeringSpec := *ybmclient.NewVpcPeeringSpec(ybVpcId, vpcPeeringName, *applicationVPCSpec)
		vpcPeeringResp, response, err := authApi.CreateVpcPeering().VpcPeeringSpec(vpcPeeringSpec).Execute()
		if err != nil {
			logrus.Errorf("Full HTTP response: %v", response)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		vpcPeeringID := vpcPeeringResp.GetData().Info.Id

		msg := fmt.Sprintf("The VPC Peering %s is being created", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))

		if viper.GetBool("wait") {
			returnStatus, err := authApi.WaitForTaskCompletion(ybVpcId, "", ybmclient.TASKTYPEENUM_CREATE_VPC_PEERING, []string{"FAILED", "SUCCEEDED"}, msg)
			if err != nil {
				logrus.Fatalf("error when getting task status: %s", err)
			}
			if returnStatus != "SUCCEEDED" {
				logrus.Fatalf("Operation failed with error: %s", returnStatus)
			}
			fmt.Printf("The VPC Peering %s has been created\n", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))

			vpcPeeringResp, response, err = authApi.GetVpcPeering(vpcPeeringID).Execute()
			if err != nil {
				logrus.Errorf("Full HTTP response: %v", response)
				logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
			}

		} else {
			fmt.Println(msg)
		}

		vpcPeeringCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVPCPeeringFormat(viper.GetString("output")),
		}

		formatter.VPCPeeringWrite(vpcPeeringCtx, []ybmclient.VpcPeeringData{vpcPeeringResp.GetData()})
	},
}

var updateVpcPeeringCmd = &cobra.Command{
	Use:   "update",
	Short: "Update the application VPC CIDRs of a VPC peering",
	Long: `Update the application VPC CIDRs of a VPC peering in YugabyteDB Aeon.

--app-vpc-cidr replaces the full list. To keep a CIDR, include it.
Applications in a removed CIDR lose access to your clusters at once, and their open connections close.
If an update fails, the peering goes to UPDATE_FAILED. Run the same command again to retry it.`,
	Run: func(cmd *cobra.Command, args []string) {
		vpcPeeringName, _ := cmd.Flags().GetString("name")
		appVpcCidr, _ := cmd.Flags().GetString("app-vpc-cidr")
		appVpcCidrs, err := parseAppVpcCidrs(appVpcCidr)
		if err != nil {
			logrus.Fatal(err)
		}

		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")

		resp, r, err := authApi.ListVpcPeerings().Execute()
		if err != nil {
			logrus.Errorf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		vpcPeering, err := findVpcPeering(resp.Data, vpcPeeringName)
		if err != nil {
			logrus.Fatalf("Error: %s\n", err)
		}
		vpcPeeringID := vpcPeering.Info.Id
		ybVpcID := vpcPeering.Spec.InternalYugabyteVpcId

		editSpec := *ybmclient.NewEditVpcPeeringSpec(*ybmclient.NewEditCustomerVpcSpec(appVpcCidrs))
		vpcPeeringResp, response, err := authApi.EditVpcPeering(vpcPeeringID).EditVpcPeeringSpec(editSpec).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", response)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		msg := fmt.Sprintf("The VPC peering %s is being updated", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))

		if viper.GetBool("wait") {
			returnStatus, err := authApi.WaitForTaskCompletion(ybVpcID, "", ybmclient.TASKTYPEENUM_EDIT_VPC_PEERING, []string{"FAILED", "SUCCEEDED"}, msg)
			if err != nil {
				logrus.Fatalf("error when getting task status: %s", err)
			}
			if returnStatus != "SUCCEEDED" {
				logrus.Fatalf("Operation failed with error: %s. The peering is in UPDATE_FAILED. Run the same command again to retry it.", returnStatus)
			}
			fmt.Printf("The VPC peering %s has been updated\n", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))

			vpcPeeringResp, response, err = authApi.GetVpcPeering(vpcPeeringID).Execute()
			if err != nil {
				logrus.Errorf("Full HTTP response: %v", response)
				logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
			}
		} else {
			fmt.Println(msg)
		}

		vpcPeeringCtx := formatter.Context{
			Output: os.Stdout,
			Format: formatter.NewVPCPeeringFormat(viper.GetString("output")),
		}
		formatter.VPCPeeringWrite(vpcPeeringCtx, []ybmclient.VpcPeeringData{vpcPeeringResp.GetData()})
	},
}

var deleteVpcPeeringCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete VPC peering",
	Long:  "Delete VPC peering in YugabyteDB Aeon",
	PreRun: func(cmd *cobra.Command, args []string) {
		viper.BindPFlag("force", cmd.Flags().Lookup("force"))
		vpcPeeringName, _ := cmd.Flags().GetString("name")
		err := util.ConfirmCommand(fmt.Sprintf("Are you sure you want to delete %s: %s", "VPC peering", vpcPeeringName), viper.GetBool("force"))
		if err != nil {
			logrus.Fatal(err)
		}
	},
	Run: func(cmd *cobra.Command, args []string) {
		vpcPeeringName, _ := cmd.Flags().GetString("name")

		authApi, err := ybmAuthClient.NewAuthApiClient()
		if err != nil {
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		authApi.GetInfo("", "")

		resp, r, err := authApi.ListVpcPeerings().Execute()
		if err != nil {
			logrus.Errorf("Full HTTP response: %v", r)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}

		// check vpcPeeringName exists
		vpcPeering, err := findVpcPeering(resp.Data, vpcPeeringName)
		if err != nil {
			logrus.Fatalf("Error: %s\n", err)
		}
		vpcPeeringId := vpcPeering.Info.Id
		ybvpcID := vpcPeering.Spec.InternalYugabyteVpcId

		response, err := authApi.DeleteVpcPeering(vpcPeeringId).Execute()
		if err != nil {
			logrus.Debugf("Full HTTP response: %v", response)
			logrus.Fatal(ybmAuthClient.GetApiErrorDetails(err))
		}
		msg := fmt.Sprintf("VPC peering %s is being terminated", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))

		if viper.GetBool("wait") {
			returnStatus, err := authApi.WaitForTaskCompletion(ybvpcID, "", ybmclient.TASKTYPEENUM_DELETE_VPC_PEERING, []string{"FAILED", "SUCCEEDED"}, msg)
			if err != nil {
				logrus.Fatalf("error when getting task status: %s", err)
			}
			if returnStatus != "SUCCEEDED" {
				logrus.Fatalf("Operation failed with error: %s", returnStatus)
			}
			fmt.Printf("VPC peering %s has been terminated.\n", formatter.Colorize(vpcPeeringName, formatter.GREEN_COLOR))
			return
		}
		fmt.Println(msg)
	},
}

func init() {
	VPCPeeringCmd.AddCommand(listVpcPeeringCmd)
	listVpcPeeringCmd.Flags().String("name", "", "[OPTIONAL] Name for the VPC peering.")

	VPCPeeringCmd.AddCommand(createVpcPeeringCmd)
	createVpcPeeringCmd.Flags().SortFlags = false
	createVpcPeeringCmd.Flags().String("name", "", "[REQUIRED] Name for the VPC peering.")
	createVpcPeeringCmd.MarkFlagRequired("name")
	createVpcPeeringCmd.Flags().String("yb-vpc-name", "", "[REQUIRED] Name of the YugabyteDB Aeon VPC.")
	createVpcPeeringCmd.MarkFlagRequired("yb-vpc-name")
	createVpcPeeringCmd.Flags().String("cloud-provider", "", "[REQUIRED] Cloud of the VPC with which to peer. AWS or GCP.")
	createVpcPeeringCmd.MarkFlagRequired("cloud-provider")
	createVpcPeeringCmd.Flags().String("app-vpc-name", "", "[OPTIONAL] Name of the application VPC. Required for GCP. Not applicable for AWS.")
	createVpcPeeringCmd.Flags().String("app-vpc-project-id", "", "[OPTIONAL] Project ID of the application VPC. Required for GCP. Not applicable for AWS.")
	createVpcPeeringCmd.Flags().String("app-vpc-cidr", "", "[OPTIONAL] CIDR of the application VPC. Takes a comma-separated list for more than one CIDR. Required for AWS. Optional for GCP.")
	createVpcPeeringCmd.Flags().String("app-vpc-account-id", "", "[OPTIONAL] Account ID of the application VPC. Required for AWS. Not applicable for GCP.")
	createVpcPeeringCmd.Flags().String("app-vpc-id", "", "[OPTIONAL] ID of the application VPC. Required for AWS. Not applicable for GCP.")
	createVpcPeeringCmd.Flags().String("app-vpc-region", "", "[OPTIONAL] Region of the application VPC. Required for AWS. Not applicable for GCP.")

	util.AddCommandIfFeatureFlag(VPCPeeringCmd, updateVpcPeeringCmd, util.VPC_PEERING_UPDATE)
	updateVpcPeeringCmd.Flags().SortFlags = false
	updateVpcPeeringCmd.Flags().String("name", "", "[REQUIRED] Name of the VPC peering.")
	updateVpcPeeringCmd.MarkFlagRequired("name")
	updateVpcPeeringCmd.Flags().String("app-vpc-cidr", "", "[REQUIRED] Comma-separated list of all the application VPC CIDRs. It replaces the current list.")
	updateVpcPeeringCmd.MarkFlagRequired("app-vpc-cidr")

	VPCPeeringCmd.AddCommand(deleteVpcPeeringCmd)
	deleteVpcPeeringCmd.Flags().String("name", "", "[REQUIRED] Name for the VPC peering.")
	deleteVpcPeeringCmd.MarkFlagRequired("name")
	deleteVpcPeeringCmd.Flags().BoolP("force", "f", false, "Bypass the prompt for non-interactive usage")
}
