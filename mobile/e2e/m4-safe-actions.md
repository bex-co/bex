# m4 authenticated device qualification

Run this release gate against a disposable, non-production workspace on one physical iOS device and one physical Android device. Source-level completion does not claim this checklist has been executed with production tenant credentials.

## Setup

- Create one service with a successful deploy plus one active deploy that can be canceled.
- Create one Postgres instance and one Key Value instance in actionable states.
- Include one protected environment so the server-required confirmation phrase is exercised.
- Keep the dashboard audit/event views open as independent server evidence.

## Actions

- Trigger a deploy, cancel the active deploy, and roll back to a known successful deploy. Confirm each dialog binds the intended service/deploy id and that history converges without duplicate operations.
- Restart, suspend, and resume the service. Confirm unsupported/transitional states remove the corresponding control.
- Open a static site: it offers Suspend and no Restart, shows Outbound network alone, and its logs open on Build.
- Restart, suspend, and resume Postgres; suspend and resume Key Value. Confirm Key Value never offers restart.
- On the protected resource, verify the first refusal displays the exact server phrase and requires a second explicit confirmation.
- Remove the caller's `can_operate` relation and verify authorization denial is explained without optimistic success.

## Text size

- Open the page of a service above Free, of a Postgres database and of a Key Value store. With each open, set the phone's largest text size and then the normal one again: every chart is whole inside its card, beside its value, and so is every other value. Then start the app at the largest size, and go to the normal one and back on the same pages: at the largest size each chart is whole below its value. On a cron job's page every run keeps its state inside the card.
- On an iPhone, with bex on the phone's own color scheme, type a word into the search field of Status and open Activity. Set the phone's largest text size, then its other color scheme, then the normal text size, and open Status: the word is still there, in the size of the text around it, and so is the field's hint once the word is deleted.
- On Android, open a service's page. In the phone's settings choose the largest font size, then the largest display size, then bold text, and return to bex each time: the same page is there, in the new size, with its rows and charts as after a fresh start. With bold text on, every text is bolder than before, except the number on **Alerts**, and none is cut: look at Status, the service's page, **New session** and the menu, at the normal and at the largest font size. Do the same with a task half written in **New session**: the text is still there, and so is the button that sends it. Then set each back with the page open. The nightly walk does this too ("text size").
- On Android, with an unread alert, set the phone's largest display size and start bex. Choose the smallest one, once with **Status** open and once with a service's page over it: on **Status** the hint in the search field and the number on **Alerts** are whole, as large as after a fresh start, and so is a word typed into the field. With the service's page open, turn bold text on and go back: the hint is bold. The nightly walk does this too ("smaller display size").
- On Android, close the app, start it from an invitation link, leave with Back and open it from its icon. It opens on a loaded page, never on "Workspace unavailable".

## Network and lifecycle

- Interrupt the network after confirming an action but before the response arrives. Verify the result is reported as possibly committed, no blind retry is offered, and pull-to-refresh reconciles server truth before another confirmation.
- Verify every confirmation names the workspace, and that VoiceOver and TalkBack read it.
- Double-tap every confirmation and verify the server records at most one intended operation.
- Background and foreground the app during convergence. Verify current server state refreshes and no stale result crosses a workspace/logout boundary.

## Negative scope

- Verify there is no route or control for deletion, PITR, failover, workspace/billing administration, plans, scaling, autoscaling, registry credentials, API/SSH keys, connection allowlists, or build/settings configuration.
- Verify the dashboard event/audit evidence names the same authorized action and target shown on the phone.
