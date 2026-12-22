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

package formatter

import (
	"encoding/json"
	"fmt"

	"github.com/sirupsen/logrus"
	ybmclient "github.com/yugabyte/yugabytedb-managed-go-client-internal"
)

const (
	defaultVpcZoneIdsListing = "table {{.ZoneId}}\t{{.ZoneName}}"
	zoneIdHeader             = "Zone ID"
	zoneNameHeader           = "Zone Name"
	maxZonesHeader           = "Max zones per VPC"
)

type VpcZoneIdContext struct {
	HeaderContext
	Context
	c ybmclient.AvailabilityZoneMapping
}

type VpcZoneIdsFullContext struct {
	HeaderContext
	Context
	data ybmclient.AwsVpcZoneIdsData
}

func NewVpcZoneIdsFormat(source string) Format {
	switch source {
	case "table", "":
		format := defaultVpcZoneIdsListing
		return Format(format)
	default: // custom format or json or pretty
		return Format(source)
	}
}

// VpcZoneIdsWrite renders the availability zones that can be chosen for an AWS VPC
func VpcZoneIdsWrite(ctx Context, data ybmclient.AwsVpcZoneIdsData) error {
	if ctx.Format.IsJSON() || ctx.Format.IsPrettyJson() {
		fullCtx := &VpcZoneIdsFullContext{data: data}
		fullCtx.Header = SubHeaderContext{}
		render := func(format func(subContext SubContext) error) error {
			return format(fullCtx)
		}
		return ctx.Write(fullCtx, render)
	}

	if ctx.Format.IsTable() {
		fmt.Fprintf(ctx.Output, "%s: %d\n\n", maxZonesHeader, data.GetMaxZones())
	}

	render := func(format func(subContext SubContext) error) error {
		for _, zone := range data.GetZones() {
			err := format(&VpcZoneIdContext{c: zone})
			if err != nil {
				logrus.Debugf("Error rendering availability zone: %v", err)
				return err
			}
		}
		return nil
	}
	return ctx.Write(NewVpcZoneIdContext(), render)
}

// NewVpcZoneIdContext creates a new context for rendering an availability zone
func NewVpcZoneIdContext() *VpcZoneIdContext {
	zoneCtx := VpcZoneIdContext{}
	zoneCtx.Header = SubHeaderContext{
		"ZoneId":   zoneIdHeader,
		"ZoneName": zoneNameHeader,
	}
	return &zoneCtx
}

func (c *VpcZoneIdContext) ZoneId() string {
	return c.c.GetZoneId()
}

func (c *VpcZoneIdContext) ZoneName() string {
	return c.c.GetZoneName()
}

func (c *VpcZoneIdContext) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.c)
}

func (c *VpcZoneIdsFullContext) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.data)
}
