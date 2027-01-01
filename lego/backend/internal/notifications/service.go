/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package notifications is the deploy-notification feature (w3/m9, w3/005):
// email a workspace's members when one of its services' deploys fails (a
// deploy starting or going live is never emailed, as on Render),
// matching Render's /notification-settings surface. It has two seams: the
// caller-facing GetSettings/UpdateSettings verbs (REST/GraphQL/MCP, this
// package's own Service methods, each authorized like any other verb), and
// NotifyDeploy,
// which the control-plane reconciler calls directly (not a caller verb — see
// internal/store.DeployNotifier) the instant it closes a deploy row. Delivery
// reuses the w4/m12 invite-email pattern: best-effort, logged not returned,
// over the shared mailer.SMTP relay.
package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/textproto"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/email"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// NotificationsStore is the slice of the control-plane store this feature
// reads/writes through. *store.PGStore satisfies it structurally.
type NotificationsStore interface {
	GetNotificationSettings(ctx context.Context, tenantID, subject string) (store.NotificationSettings, error)
	UpsertNotificationSettings(ctx context.Context, tenantID, subject string, deployStarted, deploySucceeded, deployFailed bool) (store.NotificationSettings, error)
	UpsertNotificationPushPolicy(ctx context.Context, tenantID, subject string, policy json.RawMessage) (store.NotificationSettings, error)
	ListNotifyRecipients(ctx context.Context, tenantID string) ([]store.NotifyRecipient, error)
	UpsertDevicePushSubscription(ctx context.Context, sub store.DevicePushSubscription) (store.DevicePushSubscription, error)
	ListOwnDevicePushSubscriptions(ctx context.Context, tenantID, subject string) ([]store.DevicePushSubscription, error)
	RevokeDevicePushSubscription(ctx context.Context, tenantID, subject, deviceID string) (bool, error)
	RevokeDevicePushSession(ctx context.Context, subject, deviceID, sessionID string) ([]string, error)
	DevicePushSubscriptionWorkspaces(ctx context.Context, subject, deviceID string) ([]string, error)
	RevokeWebPushBrowser(ctx context.Context, subject, browserID string) ([]string, error)
	RevokeAllDevicePushSubscriptions(ctx context.Context, tenantID, subject string) (int64, error)
	UpsertWebPushSubscription(ctx context.Context, sub store.WebPushSubscription) (store.WebPushSubscription, error)
	ListOwnWebPushSubscriptions(ctx context.Context, tenantID, subject string) ([]store.WebPushSubscription, error)
	RevokeWebPushSubscription(ctx context.Context, tenantID, subject, browserID string) (bool, error)
	RevokeAllWebPushSubscriptions(ctx context.Context, tenantID, subject string) (int64, error)
	ListOwnPushNotifications(ctx context.Context, tenantID, subject string, limit int, excludeKinds []string) ([]store.PushNotification, error)
	MarkOwnPushNotificationRead(ctx context.Context, tenantID, subject, eventID string, at time.Time) (bool, error)
	PushNotificationWorkspaces(ctx context.Context, subject, eventID string) ([]string, error)
	CountUnreadPushNotifications(ctx context.Context, tenantID, subject string, excludeKinds []string) (int64, error)
	OwnerPolicyStore
}

// Mailer delivers an email with a plain-text body and an optional HTML
// alternative — the same seam members.Service uses, kept as this package's own
// interface (rather than importing members') so feature packages stay
// independent; mailer.SMTP satisfies both structurally.
type Mailer interface {
	Send(ctx context.Context, to, subject, text, html string) error
}

// EmailLookup resolves a subject's email from the identity provider — the
// same seam members.Service.Identities uses, kept as this package's own
// interface for the same independence reason. The composition root's
// identityEmailLookup adapter satisfies both.
type EmailLookup interface {
	// LookupEmails resolves many subjects' emails in one batched read that
	// asks the identity provider for no credentials (w5/133). A subject that
	// did not resolve is absent. An error says some subjects could not be
	// read, so their absence is not a missing address (w5/m136).
	LookupEmails(ctx context.Context, subjects []string) (map[string]string, error)
}

type billingOwnerStore interface {
	ListBillingOwnerSubjects(context.Context, string) ([]string, error)
	// RecordBillingNotificationMailed adds subject to the owners the notice
	// reached, so a retry does not mail them again (w5/m136).
	RecordBillingNotificationMailed(ctx context.Context, workspaceID string, version int64, subject string) error
}

// billingAddressStore reads a workspace's plan and the billing email it
// stored (w6/m627); "" when it stored none.
type billingAddressStore interface {
	WorkspaceBillingEmail(ctx context.Context, workspaceID string) (plan, email string, err error)
}

// billingAddressRecipient is what a lifecycle notice records among the owners
// it reached once it has mailed the workspace's own billing email, so a retry
// does not mail it again. It names no address: one changed between two
// attempts is not mailed a second time.
const billingAddressRecipient = "billing-email"

// Service is the notifications feature. Store nil (BEX_CP_DB_URI unset)
// leaves the settings verbs answering core.ErrNotificationsUnavailable and
// NotifyDeploy a no-op. Mailer/Identities nil leaves NotifyDeploy a no-op too
// (nothing to send, nowhere to resolve an address) — the same degrade-quietly
// shape members.Service uses for invite delivery.
type Service struct {
	*core.Base
	Store      NotificationsStore
	Mailer     Mailer
	Identities EmailLookup
	// DashboardBaseURL (BEX_DASHBOARD_URL) builds the "View Logs" deep link in
	// the deploy email (w7/m44); empty ⇒ the link is omitted, honest-omit like
	// the invite email's link.
	DashboardBaseURL string
	// PushAvailable reflects validated Expo transport composition; it carries
	// no provider or credential detail.
	PushAvailable *bool
	// WebPushAvailable reflects validated VAPID composition. Independent of Expo.
	WebPushAvailable *bool
	// VAPIDPublicKey is the uncompressed P-256 point browsers use as
	// applicationServerKey. Empty when the channel is unset.
	VAPIDPublicKey string
	// SlackStore, Secret and SlackApp are the workspace's Slack destination
	// (w6/m1034): nil/zero leaves Slack unavailable and slackEnabled false.
	SlackStore SlackConnectionStore
	Secret     core.SecretKV
	SlackApp   SlackApp
}

// IsPushAvailable reports validated server composition without provider or
// credential detail. A nil field keeps direct unit-test/embedded construction
// backward compatible; the production composition root always supplies it.
func (s *Service) IsPushAvailable(ctx context.Context) (bool, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return false, err
	}
	return s.Store != nil && s.pushTransportAvailable(), nil
}

func (s *Service) pushTransportAvailable() bool {
	return s.PushAvailable == nil || *s.PushAvailable
}

func (s *Service) IsWebPushAvailable(ctx context.Context) (bool, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return false, err
	}
	return s.Store != nil && s.webPushTransportAvailable(), nil
}

func (s *Service) WebPushVAPIDPublicKey(ctx context.Context) (string, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return "", err
	}
	if !s.webPushTransportAvailable() {
		return "", nil
	}
	return s.VAPIDPublicKey, nil
}

func (s *Service) webPushTransportAvailable() bool {
	return s.WebPushAvailable == nil || *s.WebPushAvailable
}

// BillingNotifier is the asynchronous m52 lifecycle sink. It is deliberately
// separate from the caller-facing Service so auth/audit verb sweeps cannot
// mistake an internal worker callback for a public API verb.
type BillingNotifier struct{ Service *Service }

func (n BillingNotifier) NotifyBilling(ctx context.Context, notice store.BillingNotification, livemode bool) error {
	if n.Service == nil {
		return fmt.Errorf("billing notifier unavailable")
	}
	return n.Service.notifyBilling(ctx, notice, livemode)
}

// notifyBilling sends the lifecycle notice. Billing notices are
// mandatory operational messages to workspace admins, independent of deploy
// notification preferences. The durable billing worker owns deduplication and
// retry; this method returns delivery errors but never runs on a webhook path.
// livemode is the platform's configured Stripe mode, which labels the mail.
func (s *Service) notifyBilling(ctx context.Context, n store.BillingNotification, livemode bool) error {
	owners, ok := s.Store.(billingOwnerStore)
	if !ok {
		return fmt.Errorf("billing owner store unavailable")
	}
	if s.Mailer == nil || s.Identities == nil {
		log.Printf("notifications: billing %s for %s not emailed (SMTP or identity lookup unavailable)", n.Status, n.WorkspaceID)
		return nil
	}
	subjects, err := owners.ListBillingOwnerSubjects(ctx, n.WorkspaceID)
	if err != nil {
		return err
	}
	reached := map[string]bool{}
	for _, owner := range n.MailedTo {
		reached[owner] = true
	}
	to, addressErr := s.billingRecipients(ctx, n.WorkspaceID, subjects)
	to.shared = slices.DeleteFunc(to.shared, func(a sharedAddress) bool { return reached[a.recipient] })
	pending := slices.DeleteFunc(subjects, func(owner string) bool { return reached[owner] })
	if len(pending) == 0 && len(to.shared) == 0 {
		return addressErr
	}
	subject, msg := billingEmail(n, livemode, s.DashboardBaseURL)
	what := fmt.Sprintf("billing %s for %s", n.Status, n.WorkspaceID)
	mailed := func(recipient string) error {
		return owners.RecordBillingNotificationMailed(ctx, n.WorkspaceID, n.TransitionVersion, recipient)
	}
	return errors.Join(s.mailOwners(ctx, what, pending, to, subject, msg, mailed), addressErr,
		s.mailShared(ctx, what, to.shared, subject, msg, mailed))
}

// recipients is where a billing notice goes, read in one batched lookup
// (w5/145): each billing owner's address, and the addresses that are the
// workspace's rather than a member's.
type recipients struct {
	emails    map[string]string // owner subject → address
	lookupErr error             // some owners' addresses could not be read
	shared    []sharedAddress
}

// sharedAddress is the workspace's billing email (w6/m627) or its own email
// (w39/m6). recipient is what a lifecycle notice records once it was mailed.
type sharedAddress struct{ recipient, address string }

// billingRecipients reads owners' addresses and the workspace's shared ones:
// its billing email when its plan includes one (Pro and higher), and its own
// email while a member holds it. Each goes out once, unless an owner or
// the other has the same address. Render merged "Separate email for billing and failure
// notifications" into its billing email (docs/render-artifacts/billing-email.md).
// An owner whose address could not be read may have the same one, so the
// shared ones then wait for the notice's retry, and the lookup's error is
// returned for it.
func (s *Service) billingRecipients(ctx context.Context, workspaceID string, owners []string) (recipients, error) {
	var to recipients
	if len(owners) > 0 {
		to.emails, to.lookupErr = s.Identities.LookupEmails(ctx, owners)
	}
	taken := slices.Collect(maps.Values(to.emails))
	var errs []error
	add := func(recipient, address string, err error) {
		if err != nil {
			errs = append(errs, err)
		} else if address != "" && !containsAddress(taken, address) {
			taken = append(taken, address)
			to.shared = append(to.shared, sharedAddress{recipient, address})
		}
	}
	billing, err := s.billingAddress(ctx, workspaceID)
	add(billingAddressRecipient, billing, err)
	own, err := core.WorkspaceNoticeEmail(ctx, s.Store, s.Identities, workspaceID)
	add(store.WorkspaceEmailRecipient, own, err)
	if to.lookupErr != nil && len(to.shared) > 0 {
		to.shared = nil
		errs = append(errs, to.lookupErr)
	}
	return to, errors.Join(errs...)
}

// billingAddress is the workspace's own billing email, "" when its plan
// includes none or it set none.
func (s *Service) billingAddress(ctx context.Context, workspaceID string) (string, error) {
	st, ok := s.Store.(billingAddressStore)
	if !ok {
		return "", nil
	}
	plan, address, err := st.WorkspaceBillingEmail(ctx, workspaceID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil || !core.PlanIncludes(plan, core.FeatureBillingEmail) {
		return "", err
	}
	return address, nil
}

// mailShared sends one message to each of the workspace's shared addresses.
// One the server refused for good is logged and skipped, as an owner's is
// (mailOwners); mailed, when set, records each that was sent. The addresses
// stay out of the log.
func (s *Service) mailShared(ctx context.Context, what string, shared []sharedAddress, subject string, msg email.Message, mailed func(recipient string) error) error {
	var errs []error
	for _, to := range shared {
		if err := s.Mailer.Send(ctx, to.address, subject, msg.Text(), msg.HTML()); err != nil {
			if permanentRejection(err) {
				log.Printf("notifications: %s not emailed to the workspace's %s (address rejected: %v)", what, to.recipient, err)
				continue
			}
			errs = append(errs, err)
			continue
		}
		if mailed != nil {
			errs = append(errs, mailed(to.recipient))
		}
	}
	return errors.Join(errs...)
}

// mailBillingOwners mails workspaceID's billing owners the message compose
// builds, the scaffolding the worker notifiers (Free instance hours, build
// minutes, included bandwidth, Free database expiry) share, and the
// workspace's shared addresses beside them (billingRecipients). what names
// the email in logs. A store, mailer or identity lookup that is not wired
// logs and sends nothing; a workspace with neither is nothing to send.
func (s *Service) mailBillingOwners(ctx context.Context, workspaceID, what string, compose func() (string, email.Message, error)) error {
	return s.mailBillingOwnersMarking(ctx, workspaceID, what, compose, nil)
}

// mailBillingOwnersMarking is mailBillingOwners, calling mailed, when set, for
// each owner and shared address the email went to.
func (s *Service) mailBillingOwnersMarking(ctx context.Context, workspaceID, what string, compose func() (string, email.Message, error), mailed func(recipient string) error) error {
	if s == nil {
		return fmt.Errorf("%s: notifier unavailable", what)
	}
	owners, ok := s.Store.(billingOwnerStore)
	if !ok || s.Mailer == nil || s.Identities == nil {
		log.Printf("notifications: %s not emailed (store, SMTP or identity lookup unavailable)", what)
		return nil
	}
	subjects, err := owners.ListBillingOwnerSubjects(ctx, workspaceID)
	if err != nil {
		return err
	}
	to, addressErr := s.billingRecipients(ctx, workspaceID, subjects)
	if len(subjects) == 0 && len(to.shared) == 0 {
		return addressErr
	}
	subject, msg, err := compose()
	if err != nil {
		return err
	}
	return errors.Join(s.mailOwners(ctx, what, subjects, to, subject, msg, mailed), addressErr,
		s.mailShared(ctx, what, to.shared, subject, msg, mailed))
}

// mailOwners sends one message to each owner, at the addresses to read in one
// batched lookup. An owner the lookup could not read is an error to retry; an
// owner with no address, or one the server refused for good, is logged and
// skipped, since a retry would only mail the others again (w5/153, w5/m136).
// mailed, when set, records each owner the message reached.
func (s *Service) mailOwners(ctx context.Context, what string, owners []string, to recipients, subject string, msg email.Message, mailed func(owner string) error) error {
	text, html := msg.Text(), msg.HTML()
	emails, lookupErr := to.emails, to.lookupErr
	var errs []error
	unresolved := false
	for _, owner := range owners {
		addr := emails[owner]
		if addr == "" && lookupErr != nil {
			unresolved = true
			continue
		}
		if addr == "" {
			log.Printf("notifications: %s not emailed to owner %s (no address)", what, owner)
			continue
		}
		if err := s.Mailer.Send(ctx, addr, subject, text, html); err != nil {
			if permanentRejection(err) {
				log.Printf("notifications: %s not emailed to owner %s (address rejected: %v)", what, owner, err)
				continue
			}
			errs = append(errs, err)
			continue
		}
		if mailed != nil {
			if err := mailed(owner); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if unresolved {
		errs = append(errs, lookupErr)
	}
	return errors.Join(errs...)
}

// permanentRejection reports an SMTP reply refusing the recipient for good:
// 550 (no such mailbox), 551 (not local) or 553 (mailbox name not allowed).
// Other 5xx replies, such as a failed relay login (535), concern the relay
// rather than the owner, and are retried like a 4xx deferral.
func permanentRejection(err error) bool {
	var reply *textproto.Error
	return errors.As(err, &reply) && (reply.Code == 550 || reply.Code == 551 || reply.Code == 553)
}

// billingEmail composes one lifecycle notice. livemode is the platform's
// configured Stripe mode (BEX_STRIPE_SECRET_KEY), the same for every notice and
// every workspace: a workspace with no provider mapping used to read as test
// mode, so production's live-mode owners were mailed "Stripe Test Mode" (w21/104).
func billingEmail(n store.BillingNotification, livemode bool, dashboardBaseURL string) (string, email.Message) {
	mode := "Live Mode"
	if !livemode {
		mode = "Test Mode"
	}
	title, paragraph := "Billing status updated", "Your workspace billing status changed to "+n.Status+"."
	switch n.Status {
	case store.BillingGrace:
		title = "Payment failed — grace period started"
		paragraph = "Stripe could not collect payment. Your workspace is in a grace period."
		if n.GraceDeadline != nil {
			paragraph += " Reversible suspension is scheduled after " + n.GraceDeadline.UTC().Format(time.RFC3339) + "."
		}
	case store.BillingEnforced:
		title = "Workspace compute suspended for billing"
		paragraph = "The payment grace period ended. Workspace compute was suspended without deleting databases, key-value data, or secrets."
	case store.BillingHealthy:
		title = "Billing recovered"
		paragraph = "Payment recovered and resources changed by billing enforcement were restored. Independently suspended resources remain suspended."
		if n.Reason == store.BillingReasonNothingRestored {
			// An operator's recovery of a workspace that never paid and that billing
			// never suspended anything of: nothing was recovered or restored, and the
			// owner was told a payment failed or a suspension began, so the mail
			// retracts that without claiming either happened (w21/104).
			title = "Billing status is healthy"
			paragraph = "Your workspace billing status is healthy. Billing enforcement did not suspend any resource in this workspace, so there was nothing to restore. If you received a billing notice about a failed payment or a suspension for this workspace, it no longer applies."
		}
	case store.BillingExcluded:
		title = "Workspace excluded from collection"
		paragraph = "An operator excluded this workspace from Stripe collection."
	case store.BillingComped:
		title = "Workspace billing comp applied"
		paragraph = "An operator applied the rated-but-free billing comp."
	}
	msg := email.Message{Title: title, Paragraphs: []string{paragraph}, Footer: []string{"Stripe " + mode + " · no payment details are included in this message."}}
	if u := strings.TrimRight(dashboardBaseURL, "/"); u != "" {
		msg.CTA = &email.CTA{Lead: "Review billing and payment method", Label: "Open Billing", URL: u + "/usage"}
	}
	return "[bex " + mode + "] " + title, msg
}

// SettingsView is the JSON/GraphQL/MCP projection of a member's deploy-email
// preferences. DeployStarted and DeploySucceeded are retained on the wire for
// compatibility and always read false: a deploy starting or going live is not
// emailed, as on Render (w6/238, w6/277).
type SettingsView struct {
	DeployStarted   bool `json:"deployStarted"`
	DeploySucceeded bool `json:"deploySucceeded"`
	DeployFailed    bool `json:"deployFailed"`
}

// defaultSettings is what a member who never customized their preferences
// gets: failures are actionable; nothing else is emailed.
// The store resolves the same values for members with no explicit row.
var defaultSettings = SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: true}

func toView(n store.NotificationSettings) SettingsView {
	return SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: n.DeployFailed}
}

var (
	errNotificationSettingsPersonRequired = core.NewForbiddenError(
		"NOTIFICATION_SETTINGS_PERSON_REQUIRED",
		"personal notification settings require a signed-in person or an API key attributed to one",
		nil,
	)
	errPushPersonRequired = core.NewForbiddenError(
		"PUSH_NOTIFICATIONS_PERSON_REQUIRED",
		"push notifications belong to a signed-in person, not an API key",
		nil,
	)
)

// settingsSubject resolves the human member subject whose personal
// notification_settings row this request reads or writes (w34-routine/045).
//
//   - A human session or delegated human OAuth token (!id.IsAPIKey()) acts on
//     its own id.Subject.
//   - An attributed bex API key (id.IsAPIKey() with a recorded creator from
//     s.KeyCreator) acts on its creator's (tenant_id, subject) row — the row
//     ListNotifyRecipients and ListAlertEmailRecipients read.
//   - A key-registry lookup error fails closed with core.ErrAuthzUnavailable.
//   - Any other machine/API-key caller (an unattributed legacy key with no
//     recorded creator, an operator-provisioned machine client, or a key when
//     KeyCreators is unwired) has no human member row and is refused with
//     NOTIFICATION_SETTINGS_PERSON_REQUIRED so it cannot silently read defaults
//     or write dead orphan rows.
func (s *Service) settingsSubject(ctx context.Context) (subject string, ok bool, err error) {
	id, hasID := core.IdentityFrom(ctx)
	if !hasID || strings.TrimSpace(id.Subject) == "" {
		return "", false, nil
	}
	if !id.IsAPIKey() {
		return id.Subject, true, nil
	}
	creator, isKey, err := s.KeyCreator(ctx)
	if err != nil {
		return "", false, err
	}
	if isKey && creator != "" {
		return creator, true, nil
	}
	return "", false, errNotificationSettingsPersonRequired
}

// pushSubject resolves the signed-in human subject for native-push policy,
// device/web-push subscriptions, and the push inbox (w34-routine/045).
// Machine/API-key callers (id.IsAPIKey()) have no mobile device, browser, or
// push inbox and are refused with PUSH_NOTIFICATIONS_PERSON_REQUIRED so they
// can neither read phantom state nor write orphan rows keyed by client UUID.
func (s *Service) pushSubject(ctx context.Context) (subject string, ok bool, err error) {
	id, hasID := core.IdentityFrom(ctx)
	if !hasID || strings.TrimSpace(id.Subject) == "" {
		return "", false, nil
	}
	if id.IsAPIKey() {
		return "", false, errPushPersonRequired
	}
	return id.Subject, true, nil
}

// pushInEveryWorkspace reports whether the caller may use push settings and
// browser subscriptions in every workspace the person belongs to: their own
// browser session, the bex CLI and the mobile app (user decision 2026-12-28,
// w34-routine/239). The platform registry says whether a token is from a
// client bex provisioned, asked fresh; it also lists bex Desktop, which the
// decision does not name. ClientID is the one Hydra issued the token to. A
// registry that cannot answer is an error, never a yes.
func (s *Service) pushInEveryWorkspace(ctx context.Context) (bool, error) {
	if _, err := core.RequireBrowserSession(ctx, "", ""); err == nil {
		return true, nil
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Method != core.MethodOAuth2 || !id.Human ||
		(id.ClientID != core.RenderCLIClientID && id.ClientID != core.MobileClientID) {
		return false, nil
	}
	err := s.RefuseConnectedApp(ctx)
	if errors.Is(err, core.ErrAuthzUnavailable) {
		return false, err
	}
	return err == nil, nil
}

// requirePushWorkspace holds a caller pushInEveryWorkspace does not admit to
// its default workspace, named or not. Call it after Authorize, which refuses
// a workspace the caller is not in.
func (s *Service) requirePushWorkspace(ctx context.Context) error {
	named, ok := core.WorkspaceFrom(ctx)
	if !ok || s.Base.Workspace == nil {
		return nil
	}
	everywhere, err := s.pushInEveryWorkspace(ctx)
	if everywhere {
		return nil
	}
	if id, ok := core.IdentityFrom(ctx); ok {
		if def, ok := s.Base.Workspace.Tenant(ctx, id); ok && def == named {
			return nil
		}
	}
	if err != nil {
		return err
	}
	return core.NewForbiddenError("PUSH_WORKSPACE_SESSION_REQUIRED",
		"push settings and browser subscriptions outside your default workspace need the bex dashboard, CLI or mobile app", nil)
}

// GetSettings returns the CALLER's own deploy-notification preferences in one
// workspace — viewer-and-up, like usage's month-to-date (a personal
// preference, not a workspace-admin concern). Defaults are returned, not an
// error, for a caller who never customized them or has no tenant to key on.
//
// ownerID names the workspace, empty meaning the caller's default (w4/m128).
// It is not decoration: preferences are stored per (tenant, subject) and the
// mail fan-out joins on that pair, so before the argument existed an account
// in three workspaces could read and write exactly one of its three rows while
// the other two decided whether it got mail. Turning deploy email off did not
// stop it, and nothing in the product could show why.
func (s *Service) GetSettings(ctx context.Context, ownerID string) (SettingsView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return SettingsView{}, err
	}
	if s.Store == nil {
		return SettingsView{}, core.ErrNotificationsUnavailable
	}
	subject, hasSubject, err := s.settingsSubject(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	tenantID, ok := s.Base.Tenant(ctx)
	if !ok {
		return defaultSettings, nil
	}
	if !hasSubject {
		return defaultSettings, nil
	}
	row, err := s.Store.GetNotificationSettings(ctx, tenantID, subject)
	if errors.Is(err, store.ErrNotFound) {
		return defaultSettings, nil
	}
	if err != nil {
		return SettingsView{}, err
	}
	return toView(row), nil
}

// UpdateSettings writes the CALLER's own deploy-notification preferences in
// one workspace. Viewer-and-up, same rationale as GetSettings: every member
// manages their own notifications regardless of workspace role. ownerID names
// the workspace, empty meaning the caller's default (w4/m128).
func (s *Service) UpdateSettings(ctx context.Context, ownerID string, deployStarted, deploySucceeded, deployFailed bool) (SettingsView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return SettingsView{}, err
	}
	if s.Store == nil {
		return SettingsView{}, core.ErrNotificationsUnavailable
	}
	subject, hasSubject, err := s.settingsSubject(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	tenantID, ok := s.Base.Tenant(ctx)
	if !ok {
		return SettingsView{}, fmt.Errorf("%w: no workspace to save preferences in", core.ErrBadRequest)
	}
	if !hasSubject {
		return SettingsView{}, core.ErrForbidden
	}
	if deployStarted {
		return SettingsView{}, core.NewBadRequestError(
			"NOTIFICATION_DEPLOY_STARTED_UNSUPPORTED",
			"deployStarted cannot be true: a deploy starting is not emailed, as on Render",
			map[string]any{"field": "deployStarted"},
		)
	}
	if deploySucceeded {
		return SettingsView{}, core.NewBadRequestError(
			"NOTIFICATION_DEPLOY_SUCCEEDED_UNSUPPORTED",
			"deploySucceeded cannot be true: live deploys are not emailed, as on Render",
			map[string]any{"field": "deploySucceeded"},
		)
	}
	row, err := s.Store.UpsertNotificationSettings(ctx, tenantID, subject, false, false, deployFailed)
	if err != nil {
		return SettingsView{}, err
	}
	return toView(row), nil
}

// patchSettings is the partial update every surface shares (w2/124): a
// preference the caller leaves out (nil) keeps its stored value, and an update
// that names none changes nothing. Render has no member-level notification
// settings, so this is bex's own shape; REST has always taken it (w4/478), and
// GraphQL and MCP used to require deployFailed.
func (s *Service) patchSettings(ctx context.Context, ownerID string, deployStarted, deploySucceeded, deployFailed *bool) (SettingsView, error) {
	cur, err := s.GetSettings(ctx, ownerID)
	if err != nil {
		return SettingsView{}, err
	}
	// The other two can only be false, so a call that leaves deployFailed out
	// changes nothing. Writing back the value read above could undo another
	// call's change of it.
	if deployFailed == nil && !pick(deployStarted, false) && !pick(deploySucceeded, false) {
		return cur, nil
	}
	return s.UpdateSettings(ctx, ownerID, pick(deployStarted, cur.DeployStarted), pick(deploySucceeded, cur.DeploySucceeded), pick(deployFailed, cur.DeployFailed))
}

func pick(sent *bool, current bool) bool {
	if sent != nil {
		return *sent
	}
	return current
}

const (
	maxPushPolicyRanges    = 32
	maxPushPolicyOverrides = 100
	maxPushTimeZoneBytes   = 64
)

// PushClockRangeView is one local wall-clock interval. Weekdays use the closed
// lowercase vocabulary sunday..saturday; Start/End use HH:MM. An end earlier
// than its start crosses midnight, matching DeliveryClockRange.
type PushClockRangeView struct {
	Weekdays []string `json:"weekdays"`
	Start    string   `json:"start"`
	End      string   `json:"end"`
}

// PushServiceOverrideView overrides push delivery for exactly one service.
// Nil scalars and a nil Events pointer inherit the workspace-wide values. A
// non-nil empty Events list is an exact filter that disables every event.
type PushServiceOverrideView struct {
	ServiceID      string           `json:"serviceId"`
	Enabled        *bool            `json:"enabled,omitempty"`
	Events         *[]DeliveryEvent `json:"events,omitempty"`
	MinimumUrgency *DeliveryUrgency `json:"minimumUrgency,omitempty"`
}

// PushSettingsView is the typed public projection stored in the existing
// notification_settings row. MaxDeferralSeconds is bounded by
// MaximumDeliveryDeferral and avoids a transport-specific duration syntax.
type PushSettingsView struct {
	Enabled            bool                      `json:"enabled"`
	Events             []DeliveryEvent           `json:"events"`
	MinimumUrgency     DeliveryUrgency           `json:"minimumUrgency"`
	TimeZone           string                    `json:"timeZone"`
	WorkingHours       []PushClockRangeView      `json:"workingHours"`
	QuietHours         []PushClockRangeView      `json:"quietHours"`
	MaxDeferralSeconds int                       `json:"maxDeferralSeconds"`
	ServiceOverrides   []PushServiceOverrideView `json:"serviceOverrides"`
}

var defaultPushSettings = PushSettingsView{
	Enabled: true,
	Events: []DeliveryEvent{
		DeliveryEventDeployFailed,
		DeliveryEventServerFailed,
		DeliveryEventCronFailed,
		DeliveryEventAgentPRReady,
		DeliveryEventAgentFailed,
		DeliveryEventAgentAutomationPaused,
	},
	MinimumUrgency:     DeliveryUrgencyImportant,
	TimeZone:           "UTC",
	WorkingHours:       []PushClockRangeView{},
	QuietHours:         []PushClockRangeView{},
	MaxDeferralSeconds: int((8 * time.Hour) / time.Second),
	ServiceOverrides:   []PushServiceOverrideView{},
}

var orderedDeliveryEvents = []DeliveryEvent{
	DeliveryEventDeployStarted,
	DeliveryEventDeploySucceeded,
	DeliveryEventDeployFailed,
	DeliveryEventServerFailed,
	DeliveryEventServerAvailable,
	DeliveryEventServiceSuspended,
	DeliveryEventServiceResumed,
	DeliveryEventCronFailed,
	DeliveryEventAgentNeedsDecision,
	DeliveryEventAgentPRReady,
	DeliveryEventAgentFailed,
	DeliveryEventAgentAutomationPaused,
	DeliveryEventPostgresUnavailable,
	DeliveryEventPostgresAvailable,
	DeliveryEventKeyValueUnhealthy,
	DeliveryEventKeyValueAvailable,
	DeliveryEventPostgresBackupFailed,
	DeliveryEventPostgresRestoreFailed,
	DeliveryEventPostgresUpgradeFailed,
}

var orderedWeekdays = []struct {
	name string
	day  time.Weekday
}{
	{"sunday", time.Sunday},
	{"monday", time.Monday},
	{"tuesday", time.Tuesday},
	{"wednesday", time.Wednesday},
	{"thursday", time.Thursday},
	{"friday", time.Friday},
	{"saturday", time.Saturday},
}

// GetPushSettings returns only the caller's push policy. It deliberately has a
// separate method/surface from the byte-compatible deploy-email settings.
func (s *Service) GetPushSettings(ctx context.Context) (PushSettingsView, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return PushSettingsView{}, err
	}
	if s.Store == nil {
		return PushSettingsView{}, core.ErrNotificationsUnavailable
	}
	subject, hasSubject, err := s.pushSubject(ctx)
	if err != nil {
		return PushSettingsView{}, err
	}
	if err := s.requirePushWorkspace(ctx); err != nil {
		return PushSettingsView{}, err
	}
	tenantID, ok := s.Base.Tenant(ctx)
	if !ok {
		return clonePushSettings(defaultPushSettings), nil
	}
	if !hasSubject {
		return clonePushSettings(defaultPushSettings), nil
	}
	row, err := s.Store.GetNotificationSettings(ctx, tenantID, subject)
	if errors.Is(err, store.ErrNotFound) {
		return clonePushSettings(defaultPushSettings), nil
	}
	if err != nil {
		return PushSettingsView{}, err
	}
	if len(row.PushPolicy) == 0 {
		return clonePushSettings(defaultPushSettings), nil
	}
	var view PushSettingsView
	if err := json.Unmarshal(row.PushPolicy, &view); err != nil {
		return PushSettingsView{}, fmt.Errorf("notification push policy: %w", err)
	}
	upgradeStoredPushPolicy(&view)
	return normalizePushSettings(view)
}

// UpdatePushSettings replaces the caller's own complete push policy after
// normalization and validation against the same evaluator the worker uses.
func (s *Service) UpdatePushSettings(ctx context.Context, requested PushSettingsView) (PushSettingsView, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return PushSettingsView{}, err
	}
	if s.Store == nil {
		return PushSettingsView{}, core.ErrNotificationsUnavailable
	}
	subject, hasSubject, err := s.pushSubject(ctx)
	if err != nil {
		return PushSettingsView{}, err
	}
	if err := s.requirePushWorkspace(ctx); err != nil {
		return PushSettingsView{}, err
	}
	tenantID, ok := s.Base.Tenant(ctx)
	if !ok {
		return PushSettingsView{}, fmt.Errorf("%w: no workspace to save push preferences in", core.ErrBadRequest)
	}
	if !hasSubject {
		return PushSettingsView{}, core.ErrForbidden
	}
	normalized, err := normalizePushSettings(requested)
	if err != nil {
		return PushSettingsView{}, err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return PushSettingsView{}, fmt.Errorf("notification push policy: %w", err)
	}
	row, err := s.Store.UpsertNotificationPushPolicy(ctx, tenantID, subject, encoded)
	if err != nil {
		return PushSettingsView{}, err
	}
	var persisted PushSettingsView
	if err := json.Unmarshal(row.PushPolicy, &persisted); err != nil {
		return PushSettingsView{}, fmt.Errorf("notification push policy: %w", err)
	}
	return normalizePushSettings(persisted)
}

func normalizePushSettings(view PushSettingsView) (PushSettingsView, error) {
	view.TimeZone = strings.TrimSpace(view.TimeZone)
	if len(view.TimeZone) == 0 || len(view.TimeZone) > maxPushTimeZoneBytes || strings.ContainsRune(view.TimeZone, '\x00') {
		return PushSettingsView{}, badPushPolicy("timeZone must be between 1 and %d bytes", maxPushTimeZoneBytes)
	}
	if view.MaxDeferralSeconds <= 0 || view.MaxDeferralSeconds > int(MaximumDeliveryDeferral/time.Second) {
		return PushSettingsView{}, badPushPolicy("maxDeferralSeconds must be within (0,%d]", int(MaximumDeliveryDeferral/time.Second))
	}
	events, err := normalizeDeliveryEventList("events", view.Events)
	if err != nil {
		return PushSettingsView{}, err
	}
	view.Events = events
	if !validDeliveryUrgency(view.MinimumUrgency) {
		return PushSettingsView{}, badPushPolicy("minimumUrgency %s", deliveryUrgencyRule)
	}
	if len(view.WorkingHours) > maxPushPolicyRanges || len(view.QuietHours) > maxPushPolicyRanges {
		return PushSettingsView{}, badPushPolicy("workingHours and quietHours may contain at most %d ranges each", maxPushPolicyRanges)
	}
	view.WorkingHours, err = normalizeClockRangeViews("workingHours", view.WorkingHours)
	if err != nil {
		return PushSettingsView{}, err
	}
	view.QuietHours, err = normalizeClockRangeViews("quietHours", view.QuietHours)
	if err != nil {
		return PushSettingsView{}, err
	}
	if len(view.ServiceOverrides) > maxPushPolicyOverrides {
		return PushSettingsView{}, badPushPolicy("serviceOverrides may contain at most %d entries", maxPushPolicyOverrides)
	}
	if view.ServiceOverrides == nil {
		// Same normalization the three lists above already get: serviceOverrides
		// is a declared (GraphQL non-null) array, so "no per-service overrides"
		// must round-trip as [] rather than `null` (w4/m116/t006).
		view.ServiceOverrides = []PushServiceOverrideView{}
	}
	seenServices := make(map[string]bool, len(view.ServiceOverrides))
	for index := range view.ServiceOverrides {
		override := &view.ServiceOverrides[index]
		override.ServiceID = strings.TrimSpace(override.ServiceID)
		if !ids.IsServiceID(override.ServiceID) {
			return PushSettingsView{}, badPushPolicy("serviceOverrides[%d].serviceId must be an opaque srv- or crn- id", index)
		}
		if seenServices[override.ServiceID] {
			return PushSettingsView{}, badPushPolicy("serviceOverrides[%d].serviceId is already in an earlier override", index)
		}
		seenServices[override.ServiceID] = true
		if override.MinimumUrgency != nil && !validDeliveryUrgency(*override.MinimumUrgency) {
			return PushSettingsView{}, badPushPolicy("serviceOverrides[%d].minimumUrgency %s", index, deliveryUrgencyRule)
		}
		if override.Events != nil {
			normalized, eventErr := normalizeDeliveryEventList(fmt.Sprintf("serviceOverrides[%d].events", index), *override.Events)
			if eventErr != nil {
				return PushSettingsView{}, eventErr
			}
			override.Events = &normalized
		}
		if override.Enabled == nil && override.Events == nil && override.MinimumUrgency == nil {
			return PushSettingsView{}, badPushPolicy("serviceOverrides[%d] has no override fields", index)
		}
	}
	sort.Slice(view.ServiceOverrides, func(i, j int) bool { return view.ServiceOverrides[i].ServiceID < view.ServiceOverrides[j].ServiceID })

	if err := assertPolicyEvaluable(view); err != nil {
		return PushSettingsView{}, err
	}
	return view, nil
}

// assertPolicyEvaluable rejects a settings view that normalizes cleanly but
// that the evaluator would then refuse at delivery time, so the caller gets a
// 400 now instead of a silently undeliverable policy later. The probe input is
// synthetic and fixed — a frozen instant and placeholder identifiers — because
// only the evaluator's acceptance of the policy is under test, not its verdict.
func assertPolicyEvaluable(view PushSettingsView) error {
	policy, err := view.deliveryPolicy()
	if err != nil {
		return err
	}
	evaluator := DeliveryPolicyEvaluator{Now: func() time.Time { return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }}
	if _, err := evaluator.Evaluate(policy, DeliveryInput{
		Channel: DeliveryChannelPush, Event: DeliveryEventDeployFailed, Urgency: DeliveryUrgencyCritical,
		WorkspaceID: "tea-policy", EventWorkspaceID: "tea-policy", Subject: "policy-validator", WorkspaceRole: DeliveryRoleViewer,
	}); err != nil {
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	return nil
}

func (view PushSettingsView) deliveryPolicy() (DeliveryPolicy, error) {
	events := make(map[DeliveryEvent]bool, len(orderedDeliveryEvents))
	for _, event := range orderedDeliveryEvents {
		events[event] = false
	}
	for _, event := range view.Events {
		events[event] = true
	}
	working, err := deliveryClockRanges("workingHours", view.WorkingHours)
	if err != nil {
		return DeliveryPolicy{}, err
	}
	quiet, err := deliveryClockRanges("quietHours", view.QuietHours)
	if err != nil {
		return DeliveryPolicy{}, err
	}
	policy := DeliveryPolicy{
		Channels: map[DeliveryChannel]DeliveryChannelPolicy{DeliveryChannelPush: {
			Enabled: view.Enabled, Events: events, MinimumUrgency: view.MinimumUrgency,
		}},
		Services: map[string]DeliveryServiceOverride{},
		Schedule: DeliverySchedule{
			TimeZone: view.TimeZone, WorkingHours: working, QuietHours: quiet,
			MaxDeferral: time.Duration(view.MaxDeferralSeconds) * time.Second,
		},
	}
	for _, item := range view.ServiceOverrides {
		eventOverrides := map[DeliveryEvent]bool(nil)
		if item.Events != nil {
			eventOverrides = make(map[DeliveryEvent]bool, len(orderedDeliveryEvents))
			selected := make(map[DeliveryEvent]bool, len(*item.Events))
			for _, event := range *item.Events {
				selected[event] = true
			}
			for _, event := range orderedDeliveryEvents {
				eventOverrides[event] = selected[event]
			}
		}
		policy.Services[item.ServiceID] = DeliveryServiceOverride{Channels: map[DeliveryChannel]DeliveryChannelOverride{
			DeliveryChannelPush: {Enabled: item.Enabled, Events: eventOverrides, MinimumUrgency: item.MinimumUrgency},
		}}
	}
	return policy, nil
}

// The refusals below name the field, the entry's index and what it accepts,
// never the entry, which may be a secret pasted into the wrong field
// (w34-routine/483).

func normalizeDeliveryEventList(field string, events []DeliveryEvent) ([]DeliveryEvent, error) {
	if len(events) > len(orderedDeliveryEvents) {
		return nil, badPushPolicy("%s may contain at most %d entries", field, len(orderedDeliveryEvents))
	}
	selected := make(map[DeliveryEvent]bool, len(events))
	for i, event := range events {
		if !validDeliveryEvent(event) {
			names := make([]string, len(orderedDeliveryEvents))
			for j, known := range orderedDeliveryEvents {
				names[j] = string(known)
			}
			return nil, badPushPolicy("%s[%d] must be one of %s", field, i, strings.Join(names, "|"))
		}
		selected[event] = true
	}
	result := make([]DeliveryEvent, 0, len(selected))
	for _, event := range orderedDeliveryEvents {
		if selected[event] {
			result = append(result, event)
		}
	}
	return result, nil
}

func normalizeClockRangeViews(field string, ranges []PushClockRangeView) ([]PushClockRangeView, error) {
	result := make([]PushClockRangeView, len(ranges))
	for i, item := range ranges {
		item.Start = strings.TrimSpace(item.Start)
		item.End = strings.TrimSpace(item.End)
		if _, err := parseClockMinute(item.Start); err != nil {
			return nil, badPushPolicy("%s[%d].start must be a 24-hour HH:MM time", field, i)
		}
		if _, err := parseClockMinute(item.End); err != nil {
			return nil, badPushPolicy("%s[%d].end must be a 24-hour HH:MM time", field, i)
		}
		seen := map[string]bool{}
		for j, raw := range item.Weekdays {
			day := strings.ToLower(strings.TrimSpace(raw))
			if _, ok := weekdayNumber(day); !ok {
				return nil, badWeekday(field, i, j)
			}
			seen[day] = true
		}
		item.Weekdays = item.Weekdays[:0]
		for _, day := range orderedWeekdays {
			if seen[day.name] {
				item.Weekdays = append(item.Weekdays, day.name)
			}
		}
		result[i] = item
	}
	return result, nil
}

func deliveryClockRanges(field string, views []PushClockRangeView) ([]DeliveryClockRange, error) {
	ranges := make([]DeliveryClockRange, 0, len(views))
	for i, view := range views {
		weekdays := make([]time.Weekday, 0, len(view.Weekdays))
		for j, name := range view.Weekdays {
			weekday, ok := weekdayNumber(name)
			if !ok {
				return nil, badWeekday(field, i, j)
			}
			weekdays = append(weekdays, weekday)
		}
		ranges = append(ranges, DeliveryClockRange{Weekdays: weekdays, Start: view.Start, End: view.End})
	}
	return ranges, nil
}

func badWeekday(field string, rangeIndex, dayIndex int) error {
	names := make([]string, len(orderedWeekdays))
	for i, weekday := range orderedWeekdays {
		names[i] = weekday.name
	}
	return badPushPolicy("%s[%d].weekdays[%d] must be one of %s", field, rangeIndex, dayIndex, strings.Join(names, "|"))
}

func weekdayNumber(name string) (time.Weekday, bool) {
	for _, weekday := range orderedWeekdays {
		if weekday.name == name {
			return weekday.day, true
		}
	}
	return 0, false
}

func clonePushSettings(source PushSettingsView) PushSettingsView {
	encoded, _ := json.Marshal(source)
	var clone PushSettingsView
	_ = json.Unmarshal(encoded, &clone)
	return clone
}

func badPushPolicy(format string, args ...any) error {
	return fmt.Errorf("%w: push notification settings: %s", core.ErrBadRequest, fmt.Sprintf(format, args...))
}

// NotifyDeploy is store.DeployNotifier: called by the reconciler the instant
// it closes a deploy as succeeded or failed, in the same reconcile pass as
// the status write (the milestone's DoD). NOT a caller verb — no Authorize;
// the reconciler is a trusted internal caller, same as CloneSecreter. Build,
// pre-deploy, and update failures all use the same member preference; live
// deploys are never emailed (matching Render: Slack only, w6/238) and other
// terminal states are silently ignored.
func (s *Service) NotifyDeploy(ctx context.Context, n store.DeployNotification) {
	switch n.Status {
	case store.DeployBuildFailed, store.DeployPreDeployFailed, store.DeployUpdateFailed:
	default:
		return
	}
	policy := appv1alpha1.EffectiveNotificationsToSendFor(n.NotificationsToSend, n.NotifyOnFail)
	s.notifyDeploy(ctx, n.TenantID, n.AppName, policy, deployDetails{
		deployID:      n.DeployID,
		commitMessage: n.CommitMessage,
		commitSHA:     n.CommitSHA,
		repoURL:       n.RepoURL,
		failureReason: n.FailureReason,
	})
}

// deployDetails carries the optional per-deploy facts the email renders when
// they are available (w7/m44): the deploy id (for the "View Logs" link), the
// commit message, and the commit SHA + repo URL (for the "View commit" link).
// All empty for the started path / image-backed deploys.
type deployDetails struct {
	deployID      string
	commitMessage string
	commitSHA     string
	repoURL       string
	// failureReason is the operator's diagnosis (w7/m79) — empty on the started
	// and succeeded paths, and for a failure it could not explain.
	failureReason string
}

// notifyDeploy performs the common preference lookup and bounded email fan-out
// for both the request-time and reconcile-time notifier seams.
func (s *Service) notifyDeploy(ctx context.Context, tenantID, appName string, notificationsToSend string, details deployDetails) {
	if s.Store == nil || s.Mailer == nil {
		return
	}
	if s.Identities == nil {
		return // nowhere to resolve an address — nothing this pass can send
	}
	owner, err := StoredOwnerPolicy(s.Store)(ctx, tenantID)
	if err != nil {
		log.Printf("notifications: read notification policy for %s: %v", tenantID, err)
		return
	}
	recipients, err := s.Store.ListNotifyRecipients(ctx, tenantID)
	if err != nil {
		log.Printf("notifications: list recipients for %s: %v", tenantID, err)
		return
	}
	// The email is identical for every recipient — compose it once, before the
	// fan-out, rather than rebuilding the same URL + body inside each goroutine
	// (w7/m44 simplify). Render both bodies here too, not per-recipient.
	logsURL := s.deployLogsURL(appName, details.deployID)
	emailSubject, msg := deployEmail(appName, details, logsURL)
	text, html := msg.Text(), msg.HTML()
	// The service's level (its override, else the workspace policy) decides
	// which deploy mail is sent; under the workspace policy each member's own
	// preference then narrows it (w3/m271).
	policy := emailPolicy{owner: owner, service: notificationsToSend}
	var to []string
	for _, r := range recipients {
		if policy.wants(levelFailure, toggleFailed, memberPrefs{failed: r.DeployFailed}) {
			to = append(to, r.Subject)
		}
	}
	// The workspace's own email has no preference of its own (w39/m6).
	own := ""
	if policy.wants(levelFailure, toggleFailed, memberPrefs{failed: true}) {
		if own, err = core.WorkspaceNoticeEmail(ctx, s.Store, s.Identities, tenantID); err != nil {
			log.Printf("notifications: read the workspace email of %s: %v", tenantID, err)
		}
	}
	if len(to) == 0 && own == "" {
		return
	}
	// One batched read resolves every recipient's address (w5/145); a
	// recipient with no known address is omitted. Each send is a blocking SMTP
	// round trip, logged rather than propagated on failure (see NotifyDeploy),
	// so they run concurrently, capped: a large workspace's fan-out costs
	// about one round trip's latency instead of N in sequence.
	addrs, err := s.Identities.LookupEmails(ctx, to)
	if err != nil {
		log.Printf("notifications: some deploy recipients' addresses could not be read: %v", err)
	}
	send := slices.Collect(maps.Values(addrs))
	if own != "" && !containsAddress(send, own) {
		send = append(send, own)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, notifyConcurrency)
	for _, addr := range send {
		if addr == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := s.Mailer.Send(ctx, addr, emailSubject, text, html); err != nil {
				log.Printf("notifications: sending deploy failure email for %s to %s: %v", appName, addr, err)
			}
		}()
	}
	wg.Wait()
}

// notifyConcurrency bounds how many recipients' sends run at once — enough to
// amortize per-recipient network latency without opening an unbounded number
// of SMTP connections for a very large workspace.
const notifyConcurrency = 8

// deployLogsURL is the "View Logs" deep link to the deploy's detail page, which
// renders build/deploy logs (w7/m44). Empty when the dashboard URL is unset or
// there is no deploy id — the email then omits the link. Reuses the shared
// dashboard-URL joiner (trailing-slash-safe, guards a malformed base).
func (s *Service) deployLogsURL(appName, deployID string) string {
	if s.DashboardBaseURL == "" || appName == "" || deployID == "" {
		return ""
	}
	cfg := resourcemeta.Config{DashboardBaseURL: s.DashboardBaseURL}
	return cfg.DashboardURL(path.Join("services", appName, "deploys"), deployID)
}

// deployEmail composes the deploy notification (w7/m44): impact framing that
// matches Render's register, then — for a failure — the operator's diagnosis of
// what went wrong (w7/m79), then the commit message, a "View logs" button, and
// a "View commit" link to the repo's web commit page — each rendered only when
// its data is available (an image-backed deploy carries no commit; the logs link
// needs the dashboard URL; the commit link needs the repo URL + resolved SHA).
// Message.HTML() renders it branded; Message.Text() carries the same content.
func deployEmail(appName string, details deployDetails, logsURL string) (subject string, msg email.Message) {
	subject = fmt.Sprintf("Deploy failed: %s", appName)
	lead := fmt.Sprintf("We encountered an error during the deploy process for %q. "+
		"This means your deploy didn't complete successfully and your latest changes may not be live.", appName)
	msg = email.Message{Title: subject, Paragraphs: []string{lead}}
	// Say what went wrong before naming the commit. The reason is the one thing
	// the reader needs and the one thing this email used to omit, even though
	// the platform had already diagnosed it (w7/m79).
	if fr := strings.TrimSpace(details.failureReason); fr != "" {
		msg.Paragraphs = append(msg.Paragraphs, fr)
	}
	// The commit renders as one "Commit <sha>" block: a linked short SHA (when
	// the repo URL resolves to a web commit page) above the message. With no
	// resolvable link it stays the plain "Commit:\n<message>" paragraph — no
	// separate "View commit" line duplicating the same reference.
	cm := strings.TrimSpace(details.commitMessage)
	if cu := core.CommitURL(details.repoURL, details.commitSHA); cu != "" {
		msg.Reference = &email.Reference{Label: "Commit", Token: commitLinkLabel(cu, details.commitSHA), URL: cu, Desc: cm}
	} else if cm != "" {
		msg.Paragraphs = append(msg.Paragraphs, "Commit:\n"+cm)
	}
	if logsURL != "" {
		msg.CTA = &email.CTA{Lead: "View logs", Label: "View logs", URL: logsURL}
	}
	return subject, msg
}

// commitLinkLabel keeps the destination hostname visible next to the linked
// SHA. Self-hosted forges are supported, so a fixed host allowlist would break
// valid repos; showing the authority prevents an arbitrary stored repo URL from
// masquerading as a trusted forge in a bex-branded email.
func commitLinkLabel(commitURL, sha string) string {
	label := shortSHA(sha)
	u, err := url.Parse(commitURL)
	if err != nil || u.Hostname() == "" {
		return label
	}
	return label + " on " + u.Hostname()
}

// shortSHA abbreviates a commit SHA to its first 7 characters (the git default),
// leaving anything already shorter untouched.
func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
