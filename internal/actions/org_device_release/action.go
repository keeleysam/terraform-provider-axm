// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

// Package org_device_release implements the axm_org_device_release action, which releases devices from the organization and waits for Apple to finish.
package org_device_release

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/action/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// defaultInvokeTimeout bounds creating the activity and waiting for Apple to finish it. Activities for a handful of devices finish within a minute or two.
const defaultInvokeTimeout = 10 * time.Minute

// maxSerialNumbers is the most serial numbers the action sends in one activity. Apple's pages for POST /v1/orgDeviceActivities and OrgDeviceActivityCreateRequest document no limit on the devices relationship, so this reuses the 100 that Apple documents for command executions, as a conservative bound that also keeps one invocation reviewable.
const maxSerialNumbers = 100

// pollInterval is how often the activity's status is checked while Apple is still working.
var pollInterval = 5 * time.Second

var _ action.ActionWithConfigure = &OrgDeviceReleaseAction{}

// OrgDeviceReleaseAction sends a RELEASE_DEVICES organization device activity and polls it until Apple has finished.
type OrgDeviceReleaseAction struct {
	client *client.Client
}

// OrgDeviceReleaseActionModel is the action's configuration.
type OrgDeviceReleaseActionModel struct {
	SerialNumbers types.Set      `tfsdk:"serial_numbers"`
	Timeouts      timeouts.Value `tfsdk:"timeouts"`
}

// NewOrgDeviceReleaseAction returns the axm_org_device_release action.
func NewOrgDeviceReleaseAction() action.Action {
	return &OrgDeviceReleaseAction{}
}

func (a *OrgDeviceReleaseAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_release"
}

func (a *OrgDeviceReleaseAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Releases devices from the organization (Apple Business API 2.4, a `RELEASE_DEVICES` organization device activity) and waits until Apple has finished. **Releasing permanently removes the devices from the organization and cannot be undone:** Apple removes their device enrollment assignments, unenrolls them from the built-in device management service and removes them from blueprints. Putting a device back needs the reseller (for a device bought through one) or Apple Configurator; this provider and Apple's API cannot do it. There is no confirmation step: the action releases whatever serial numbers its configuration produces. Read the warning on this page before using it. The action fails if Apple fails to release any device, naming each one. Run it with `terraform apply -invoke=action.axm_org_device_release.<name>` or from an `action_trigger`. Requires `scope = \"business.api\"`.",
		Attributes: map[string]schema.Attribute{
			"serial_numbers": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The serial numbers of the devices to release, between 1 and 100 per invocation (Apple documents no limit for release activities, so the action uses the 100 that Apple documents for device commands). They can come from any expression, including data sources such as `axm_org_devices`; scope them carefully, as this page describes.",
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, maxSerialNumbers),
					setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"timeouts": timeouts.AttributesWithOpts(ctx, timeouts.Opts{
				InvokeDescription: "How long to wait for Apple to accept the request and finish releasing the devices, as a duration such as \"30m\". Defaults to 10 minutes. When the timeout passes first the action fails, but Apple keeps working on the activity, so the devices may still be released afterwards.",
			}),
		},
	}
}

func (a *OrgDeviceReleaseAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Action")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_org_device_release action") {
		return
	}
	a.client = c
}

func (a *OrgDeviceReleaseAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config OrgDeviceReleaseActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := config.Timeouts.Invoke(ctx, defaultInvokeTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var serials []string
	resp.Diagnostics.Append(config.SerialNumbers.ElementsAs(ctx, &serials, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	slices.Sort(serials)

	created, err := a.client.CreateOrgDeviceActivity(ctx, client.OrgDeviceActivityReleaseDevices, serials)
	if err != nil {
		var apiErr *client.APIError
		if errors.As(err, &apiErr) {
			resp.Diagnostics.AddError("Release Failed", fmt.Sprintf("Apple refused the request to release %d device(s) (%s), so none were released: %s", len(serials), strings.Join(serials, ", "), err))
		} else {
			resp.Diagnostics.AddError("Release Failed", fmt.Sprintf("The request to release %d device(s) (%s) failed without an answer from Apple: %s. It may still have reached Apple, so the devices may be released. Before invoking again, check each device with the axm_org_device data source (released_from_org_date_time is set once it is released) or look for the activity in Apple Business and read it with the axm_org_device_activity data source.", len(serials), strings.Join(serials, ", "), err))
		}
		return
	}
	resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple accepted the request to release %d device(s) (activity %s); waiting for it to finish.", len(serials), created.ID)})

	_, err = a.client.WaitForOrgDeviceActivity(ctx, created.ID, pollInterval)
	var actErr *client.ActivityError
	switch {
	case err == nil:
	case errors.As(err, &actErr):
		resp.Diagnostics.AddError("Release Failed", fmt.Sprintf("Apple did not release every device (%d requested). Devices the activity log below does not list as failed may have been released, and a release cannot be undone.\n\n%s", len(serials), err))
		return
	default:
		summary, detail := waitFailure(ctx, err, timeout, created.ID, serials)
		resp.Diagnostics.AddError(summary, detail)
		return
	}
	resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Released %d device(s) from the organization (activity %s).", len(serials), created.ID)})
}

/*
waitFailure describes an error from WaitForOrgDeviceActivity other than an *client.ActivityError, as a diagnostic summary and detail. ctx is the context the wait ran under, which classifies errors that do not wrap the context's own error.

A canceled run (Ctrl-C) and a timeout both name the activity and every requested serial number, because Apple keeps working on the activity either way and a release cannot be undone: any of the devices may have been released by the time anyone looks.
*/
func waitFailure(ctx context.Context, err error, timeout time.Duration, id string, serials []string) (string, string) {
	cause := err
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
		cause = ctx.Err()
	}
	pending := fmt.Sprintf("Apple keeps working on the activity, so some or all of these devices may still be released, and a release cannot be undone: %s. Look up the outcome with the axm_org_device_activity data source (id = %q), or read a device with the axm_org_device data source and check released_from_org_date_time.", strings.Join(serials, ", "), id)
	switch {
	case errors.Is(cause, context.Canceled):
		return "Release Canceled", fmt.Sprintf("The run was canceled while waiting for Apple to release the devices (activity %s). %s", id, pending)
	case errors.Is(cause, context.DeadlineExceeded):
		return "Release Timed Out", fmt.Sprintf("Waited %s for Apple to release the devices (activity %s). %s", timeout, id, pending)
	default:
		return "Release Failed", fmt.Sprintf("Apple accepted the request to release the devices (activity %s), but the activity's status could not be read: %s. %s", id, err, pending)
	}
}
