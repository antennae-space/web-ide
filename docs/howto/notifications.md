# Notifications

Open **Settings > Notifications** in a project to see its notification feed. The main project shows notifications from its worktrees. Use **Load older notifications** for earlier entries. The pod keeps up to 2,000 entries for up to 30 days and restores the feed after reconnecting.

Select a notification to open its conversation, question, console or plugin view. Select **Mark read** to update the read state without opening it. Your paired browser shares this state across its tabs. Windows that use local or token access share the pod owner's state. Reading a notification leaves any approval or question pending.

## Enable Web Push

Use a [relay](self-host-relay.md) and a [paired browser](account-and-devices.md). On iOS, use **Add to Home Screen** to install the relay app first.

In **Settings > Notifications**, select **Enable on this device** and grant browser permission. Select the kinds to receive. Use **Send a test** to check delivery. These settings apply to the pods of your account that this browser can reach.

The pod records each notification before sending Web Push. The feed works without browser notification permission. It also keeps entries when a window is visible, a kind is disabled, or delivery fails. The relay forwards the encrypted push payload. A click asks the pod to open the corresponding entry.
