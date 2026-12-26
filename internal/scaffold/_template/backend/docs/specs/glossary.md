# Glossary

Canonical domain language used across code, APIs, tests, and documentation in
this repository. It defines domain concepts rather than infrastructure choices.

How these concepts relate, their lifecycles, and the code-verified rules that
bind them live in [identity-and-auth.md](identity-and-auth.md). System
boundaries and adapter contracts live in [architecture.md](architecture.md);
background jobs, mail delivery, and cron schedules live in
[queue-and-scheduling.md](queue-and-scheduling.md).

## Identity language

**User**:
The canonical identity that can authenticate and use the system.
_Avoid_: Account, member (they create ambiguity about whether a concept
represents authentication, billing, tenancy, or organization membership)

**Role**:
A named set of privileges assigned to a User (`user` or `admin`).
_Avoid_: Permission group, tier

**Standard User**:
A User with the ordinary, non-administrative Role (`user`).
_Avoid_: Regular account, basic member

**Admin**:
A User whose Role (`admin`) permits administrative operations.
_Avoid_: Superuser, operator account

**Verified Email**:
The User's active email address after successful proof of ownership.
_Avoid_: Confirmed address, primary contact

**Pending Email**:
A proposed replacement email address awaiting proof of ownership. It does not
replace the Verified Email until verification succeeds.
_Avoid_: Unconfirmed email, draft email

**First Verification**:
The transition from an unverified User to a User with a Verified Email.
Verifying a Pending Email for an already-verified User is not a First
Verification.
_Avoid_: Email confirmation (when distinguishing initial activation from email
change)

**Bootstrap Admin**:
The first eligible User promoted to Admin through the initial administrative
bootstrap policy (`AUTH_BOOTSTRAP_ADMIN_EMAIL`) while no Admin exists.
_Avoid_: Seed admin, hardcoded admin
