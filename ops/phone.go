package ops

import "github.com/tomoram/code-central/api"

// The phone (Spec code-central-1446): the human's, over HTTP only, on no
// Project.

// GetPhone is get_phone: the Tailnet State, the Push Subscription, the
// last Push Notification's failure and the VAPID public key.
var GetPhone = &Definition[struct{}, api.PhoneView]{
	Name: "get_phone", Audience: HumanOnly,
	HTTP: "GET /api/phone",
	Doc:  "Get the Tailnet State, the Push Subscription, the last Push Notification's failure and the VAPID public key.",
}

// SetPushSubscription is set_push_subscription: the browser's
// PushSubscription replaces any there is.
var SetPushSubscription = &Definition[api.SetPushSubscriptionInput, api.PhoneView]{
	Name: "set_push_subscription", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/set_push_subscription",
	Doc:  "Send Push Notifications to this browser's Push Subscription, in place of any other.",
}

// ClearPushSubscription is clear_push_subscription.
var ClearPushSubscription = &Definition[struct{}, api.PhoneView]{
	Name: "clear_push_subscription", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/clear_push_subscription",
	Doc:  "Stop sending Push Notifications.",
}
