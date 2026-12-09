// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

const (
	serial1 = "FAKESN000001"
	serial2 = "FAKESN000002"
)

func addr(name string) string { return "axm_org_device_assigned_server." + name }

// assignment renders one axm_org_device_assigned_server block. An empty deadline leaves mdm_migration_deadline out.
func assignment(name, serial, serverID, deadline string) string {
	d := ""
	if deadline != "" {
		d = fmt.Sprintf("\n  mdm_migration_deadline = %q", deadline)
	}
	return fmt.Sprintf(`
resource "axm_org_device_assigned_server" %q {
  serial_number = %q
  mdm_server_id = %q%s
}
`, name, serial, serverID, d)
}

func check(f func() error) resource.TestCheckFunc {
	return func(*terraform.State) error { return f() }
}

// activityTypes returns the activity types sent so far for serial, in order.
func activityTypes(s *fakeapple.Server, serial string) []string {
	var out []string
	for _, a := range s.Activities() {
		if slices.Contains(a.Serials, serial) {
			out = append(out, a.ActivityType)
		}
	}
	return out
}

func expectActivities(s *fakeapple.Server, serial string, want ...string) resource.TestCheckFunc {
	return check(func() error {
		got := activityTypes(s, serial)
		if !slices.Equal(got, want) {
			return fmt.Errorf("activities for %s: got %v, want %v", serial, got, want)
		}
		return nil
	})
}

func expectAssigned(s *fakeapple.Server, serial, serverID string) resource.TestCheckFunc {
	return check(func() error {
		if got := s.Assigned(serial); got != serverID {
			return fmt.Errorf("%s is assigned to %q, want %q", serial, got, serverID)
		}
		return nil
	})
}

func noReleases(s *fakeapple.Server) error {
	for _, a := range s.Activities() {
		if a.ActivityType == "RELEASE_DEVICES" {
			return fmt.Errorf("RELEASE_DEVICES was sent for %v", a.Serials)
		}
	}
	return nil
}

func TestAssignedServer_assignMoveUnassign(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("test", serial1, a, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionCreate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("id"), knownvalue.StringExact(serial1)),
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("serial_number"), knownvalue.StringExact(serial1)),
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("mdm_server_id"), knownvalue.StringExact(a)),
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("mdm_migration_deadline"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("mdm_migration_status"), knownvalue.Null()),
					statecheck.ExpectIdentityValue(addr("test"), tfjsonpath.New("serial_number"), knownvalue.StringExact(serial1)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, a),
					expectActivities(s, serial1, "ASSIGN_DEVICES"),
					check(func() error {
						if got := s.Activities()[0].ServerID; got != a {
							return fmt.Errorf("ASSIGN_DEVICES sent to %q, want %q", got, a)
						}
						return nil
					}),
				),
			},
			{
				Config: assignment("test", serial1, b, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("test"), tfjsonpath.New("mdm_server_id"), knownvalue.StringExact(b)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, b),
					expectActivities(s, serial1, "ASSIGN_DEVICES", "ASSIGN_DEVICES"),
					check(func() error {
						if got := s.Activities()[1].ServerID; got != b {
							return fmt.Errorf("second ASSIGN_DEVICES sent to %q, want %q", got, b)
						}
						return nil
					}),
				),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if got := s.Assigned(serial1); got != "" {
				return fmt.Errorf("device still assigned to %q after destroy", got)
			}
			got := activityTypes(s, serial1)
			if want := []string{"ASSIGN_DEVICES", "ASSIGN_DEVICES", "UNASSIGN_DEVICES"}; !slices.Equal(got, want) {
				return fmt.Errorf("activities: got %v, want %v", got, want)
			}
			if last := s.Activities()[2]; last.ServerID != b {
				return fmt.Errorf("UNASSIGN_DEVICES sent with server %q, want %q", last.ServerID, b)
			}
			return noReleases(s)
		},
	})
}

// TestAssignedServer_destroyWhenMovedElsewhere refreshes before destroying, so state already records the other server (plugin-testing destroys with -refresh=false). Destroy must still leave the device alone.
func TestAssignedServer_destroyWhenMovedElsewhere(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("test", serial1, a, ""),
				Check:  expectAssigned(s, serial1, a),
			},
			{
				PreConfig:          func() { s.SetAssigned(serial1, b) },
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              resource.TestCheckResourceAttr(addr("test"), "mdm_server_id", b),
			},
			{
				Config:  assignment("test", serial1, a, ""),
				Destroy: true,
				Check: check(func() error {
					if got := s.Assigned(serial1); got != b {
						return fmt.Errorf("device is on %q after destroy, want it left on %q", got, b)
					}
					if got := activityTypes(s, serial1); !slices.Equal(got, []string{"ASSIGN_DEVICES"}) {
						return fmt.Errorf("destroy sent an activity: %v", got)
					}
					return nil
				}),
			},
		},
	})
}

func TestAssignedServer_drift(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("test", serial1, a, ""),
			},
			{
				PreConfig:          func() { s.SetAssigned(serial1, b) },
				Config:             assignment("test", serial1, a, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: assignment("test", serial1, a, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, a),
					expectActivities(s, serial1, "ASSIGN_DEVICES", "ASSIGN_DEVICES"),
				),
			},
		},
	})
}

func TestAssignedServer_unassignedRemovesFromState(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("test", serial1, a, ""),
			},
			{
				PreConfig: func() { s.SetAssigned(serial1, "") },
				Config:    assignment("test", serial1, a, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionCreate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, a),
					expectActivities(s, serial1, "ASSIGN_DEVICES", "ASSIGN_DEVICES"),
				),
			},
		},
	})
}

func TestAssignedServer_partialFailureIsError(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	failed := regexp.MustCompile(`(?s)COMPLETED_WITH_ERRORS.*` + serial1)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { s.SetActivityOutcome("COMPLETED_WITH_ERRORS") },
				Config:      assignment("test", serial1, a, ""),
				ExpectError: failed,
			},
			{
				PreConfig: func() { s.SetActivityOutcome("COMPLETED_WITH_SUCCESS") },
				Config:    assignment("test", serial1, a, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionCreate)},
				},
				Check: expectAssigned(s, serial1, a),
			},
			{
				PreConfig:   func() { s.SetActivityOutcome("COMPLETED_WITH_ERRORS") },
				Config:      assignment("test", serial1, b, ""),
				ExpectError: failed,
			},
			{
				PreConfig: func() { s.SetActivityOutcome("COMPLETED_WITH_SUCCESS") },
				Config:    assignment("test", serial1, b, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr("test"), plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr("test"), tfjsonpath.New("mdm_server_id"), knownvalue.StringExact(b)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, b),
					expectActivities(s, serial1, "ASSIGN_DEVICES", "ASSIGN_DEVICES", "ASSIGN_DEVICES", "ASSIGN_DEVICES"),
				),
			},
		},
	})
}

func TestAssignedServer_migrationDeadline(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	for _, serial := range []string{serial1, serial2} {
		s.AddOrgDevice(serial, "iPhone")
		s.SetAssigned(serial, a)
		s.SetMdmMigrationCapable(serial, true)
	}
	acctest.UseFake(t, s)

	base := time.Now().UTC().Truncate(time.Second)
	t1 := base.Add(30 * 24 * time.Hour)
	t2 := base.Add(45 * 24 * time.Hour)
	t3 := base.Add(60 * 24 * time.Hour)
	d1 := t1.Format(time.RFC3339)
	d2 := t2.In(time.FixedZone("EST", -5*3600)).Format(time.RFC3339)
	d3 := t3.Format(time.RFC3339)
	apple := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

	deadlineSent := func(index int, activityType, serial, deadline, serverID string) resource.TestCheckFunc {
		return check(func() error {
			all := s.Activities()
			if len(all) <= index {
				return fmt.Errorf("only %d activities sent", len(all))
			}
			got := all[index]
			if got.ActivityType != activityType || !slices.Equal(got.Serials, []string{serial}) || got.Deadline != deadline || got.ServerID != serverID {
				return fmt.Errorf("activity %d: got %+v, want %s for %s with deadline %q and server %q", index, got, activityType, serial, deadline, serverID)
			}
			return nil
		})
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("one", serial1, b, d1) + assignment("two", serial2, b, d1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_migration_deadline"), knownvalue.StringExact(d1)),
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_migration_status"), knownvalue.StringExact("REQUESTED")),
					statecheck.ExpectKnownValue(addr("two"), tfjsonpath.New("mdm_migration_status"), knownvalue.StringExact("REQUESTED")),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, b),
					expectAssigned(s, serial2, b),
					expectActivities(s, serial1, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE"),
					expectActivities(s, serial2, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE"),
					check(func() error {
						for _, act := range s.Activities() {
							if act.Deadline != apple(t1) || act.ServerID != b {
								return fmt.Errorf("unexpected activity %+v, want deadline %q and server %q", act, apple(t1), b)
							}
						}
						return nil
					}),
				),
			},
			{
				Config: assignment("one", serial1, b, d2) + assignment("two", serial2, b, d1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_migration_deadline"), knownvalue.StringExact(d2)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectActivities(s, serial1, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE", "UPDATE_MDM_MIGRATION_DEADLINE"),
					expectActivities(s, serial2, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE"),
					deadlineSent(2, "UPDATE_MDM_MIGRATION_DEADLINE", serial1, apple(t2), ""),
					check(func() error {
						if got := s.MdmMigration(serial1).Deadline; got != apple(t2) {
							return fmt.Errorf("fake deadline for %s is %q, want %q", serial1, got, apple(t2))
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() {
					m := s.MdmMigration(serial2)
					m.Status = "SUCCESS"
					m.Deadline = apple(base.Add(time.Hour))
					s.SetMdmMigration(serial2, m)
				},
				Config:   assignment("one", serial1, b, d2) + assignment("two", serial2, b, d1),
				PlanOnly: true,
			},
			{
				Config: assignment("one", serial1, b, "") + assignment("two", serial2, b, d3),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_migration_deadline"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_migration_status"), knownvalue.Null()),
					statecheck.ExpectKnownValue(addr("two"), tfjsonpath.New("mdm_migration_deadline"), knownvalue.StringExact(d3)),
					statecheck.ExpectKnownValue(addr("two"), tfjsonpath.New("mdm_migration_status"), knownvalue.StringExact("SUCCESS")),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					expectActivities(s, serial1, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE", "UPDATE_MDM_MIGRATION_DEADLINE", "CANCEL_MDM_MIGRATION", "ASSIGN_DEVICES"),
					expectActivities(s, serial2, "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE"),
					expectAssigned(s, serial1, b),
					check(func() error {
						if m := s.MdmMigration(serial1); m.Status != "" || m.Deadline != "" {
							return fmt.Errorf("migration of %s not canceled: %+v", serial1, m)
						}
						return nil
					}),
				),
			},
			{
				Config:   assignment("one", serial1, b, "") + assignment("two", serial2, b, d3),
				PlanOnly: true,
			},
		},
		CheckDestroy: func(*terraform.State) error { return noReleases(s) },
	})
}

func TestAssignedServer_deadlineOnIncapableDevice(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	b := s.AddMdmServer("Server B")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, a)
	acctest.UseFake(t, s)

	deadline := time.Now().UTC().Add(30 * 24 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      assignment("test", serial1, b, deadline),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`(?s)` + serial1 + `.*isMdmMigrationCapable`),
			},
			{
				Config:      assignment("test", serial1, b, time.Now().UTC().Add(100*24*time.Hour).Format(time.RFC3339)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`at most 90 days`),
			},
			{
				Config:      assignment("test", serial1, b, "next tuesday"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`RFC 3339`),
			},
			{
				Config: assignment("test", serial1, b, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					expectAssigned(s, serial1, b),
					expectActivities(s, serial1, "ASSIGN_DEVICES"),
				),
			},
		},
	})
}

func TestAssignedServer_importBySerial(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	s.AddOrgDevice(serial1, "iPhone")
	s.AddOrgDevice(serial2, "iPad")
	s.SetAssigned(serial1, a)
	s.SetAssigned(serial2, a)
	acctest.UseFake(t, s)

	config := assignment("one", serial1, a, "") + assignment("two", serial2, a, "")
	imports := fmt.Sprintf(`
import {
  to = %s
  id = %q
}

import {
  to       = %s
  identity = { serial_number = %q }
}
`, addr("one"), serial1, addr("two"), serial2)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config + imports,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr("one"), plancheck.ResourceActionNoop),
						plancheck.ExpectResourceAction(addr("two"), plancheck.ResourceActionNoop),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("id"), knownvalue.StringExact(serial1)),
					statecheck.ExpectKnownValue(addr("one"), tfjsonpath.New("mdm_server_id"), knownvalue.StringExact(a)),
					statecheck.ExpectKnownValue(addr("two"), tfjsonpath.New("id"), knownvalue.StringExact(serial2)),
					statecheck.ExpectKnownValue(addr("two"), tfjsonpath.New("serial_number"), knownvalue.StringExact(serial2)),
					statecheck.ExpectIdentityValue(addr("two"), tfjsonpath.New("serial_number"), knownvalue.StringExact(serial2)),
				},
				Check: check(func() error {
					if n := len(s.Activities()); n != 0 {
						return fmt.Errorf("import sent %d activities", n)
					}
					return nil
				}),
			},
			{
				ResourceName:            addr("one"),
				ImportState:             true,
				ImportStateId:           serial1,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				ResourceName:            addr("one"),
				ImportState:             true,
				ImportStateId:           "NOSUCHSERIAL",
				ExpectError:             regexp.MustCompile(`(?i)cannot import non-existent remote object|not assigned`),
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}

// TestAssignedServer_assignedOnRequestedServerSendsNothing covers adoption at create: a device already on the configured server needs no activity.
func TestAssignedServer_assignedOnRequestedServerSendsNothing(t *testing.T) {
	s := fakeapple.New(t)
	a := s.AddMdmServer("Server A")
	s.AddOrgDevice(serial1, "Mac")
	s.SetAssigned(serial1, a)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: assignment("test", serial1, a, ""),
				Check: check(func() error {
					if got := activityTypes(s, serial1); len(got) != 0 {
						return fmt.Errorf("activities sent for a device already on the server: %v", got)
					}
					return nil
				}),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if got := strings.Join(activityTypes(s, serial1), ","); got != "UNASSIGN_DEVICES" {
				return fmt.Errorf("destroy activities: %q", got)
			}
			return nil
		},
	})
}
