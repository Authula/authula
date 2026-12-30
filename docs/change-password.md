# Change password

`POST /email-password/change-password` supports two flows on one route.

## Request shapes

Provide `new_password` and exactly one credential.

Password reset flow. The caller does not need a session:

```json
{
  "verification_token": "reset-token",
  "new_password": "new-secret"
}
```

Current password flow. The caller needs an active session:

```json
{
  "current_password": "old-secret",
  "new_password": "new-secret"
}
```

The legacy names `token` (for `verification_token`) and `password`
(for `new_password`) still work. The server rejects the request with
`422` if the request uses both credential types, both names for one
field, or a missing or blank credential or password. The server checks
this shape before it checks authentication or looks up the token.

Passwords are not trimmed anywhere in the email-password plugin
(sign-up, sign-in, and change password). Leading and trailing
whitespace is part of the password. The server trimmed passwords
before this change. Verification tokens are trimmed. A password that
is empty or all whitespace is rejected at validation instead of being
trimmed to empty; the raw password is never modified.

## Current password flow

The handler takes the user id and session id from the request context
only. It does not take them from the request body. Any user actor with
an active session record can use this flow. This includes cookie
sessions and bearer sessions, such as JWTs that carry a session id.

Authentication hooks only run on routes listed in the route mappings.
Enabling the session or bearer plugin is not enough on its own. Map
this route to the matching optional hook so password resets keep
working without a session:

```go
authula.WithRouteMappings([]models.RouteMapping{
    {
        Paths:   []string{"POST:/email-password/change-password"},
        Plugins: []string{"session.auth.optional"}, // or "bearer.auth.optional"
    },
})
```

Without this mapping the handler sees no user or session and the
current password flow always returns `401`.

The use case checks, in order, the request shape, the session, the
current password, and the new password rules. It verifies that the
session exists, has not expired, and belongs to the user. It verifies
`current_password` through the password service. Missing or expired
sessions, sessions from another user, a missing email account, and a
wrong current password all return the same generic `401` response.

Both flows apply the configured minimum and maximum password length.
Both flows reject a new password that matches the stored password.
Weak or reused passwords return `422`.

## Effects of a successful change

Both flows run the shared before and after change-password hooks,
hash and store the new password, publish the `user.changed_password`
event, and send the changed-password notification. The event metadata
contains a non-secret `flow` value: `token` or `current_password`.

The current password flow also does the following after the password
is stored:

- Revokes every other session for the user. The current session stays
  unchanged, with the same id, token, and expiry.
- Deletes outstanding password-reset verification tokens for the user.

If session revocation, reset-token cleanup, or the after-change hook
fails in the current password flow, the server logs the failure and
still returns success. The password change is already stored at that
point. The before-change hook runs before the store and can reject
the change. The token flow keeps its previous post-save behaviour.

Session deletion ends cookie sessions and refresh tokens at once. It
does not revoke access JWTs at once. An access JWT can stay valid
until it expires.

## Rate limiting

The email-password plugin adds no rate-limit rule to this route. The
route is unprotected unless your application configures rate
limiting. Enable the rate-limit plugin and add a rule for this route
in its configuration, for example with a `CustomRules` entry keyed
`POST:/email-password/change-password` (adjust the path to your base
path) with the window and maximum count you allow.
