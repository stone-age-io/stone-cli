# Security policy

## Reporting a vulnerability

Open the [Security tab](https://github.com/stone-age-io/stone-cli/security) and choose
**Report a vulnerability**. The report stays private until there is a fix.
Please do not open a public issue for anything that leaks a credential.

This is a one-maintainer project. Expect an acknowledgement within 5 working
days and a first assessment within 15. If you have heard nothing after two
weeks, write in the report again: the notification was missed.

## Supported versions

Only the newest release gets fixes. There are no maintenance branches, before
or after 1.0, so upgrade to get a fix.

## What to look at first

`stone` holds no authority of its own. The platform's API rules decide what a
session may do, and a gap there belongs in the
[platform's policy](https://github.com/stone-age-io/platform/blob/main/SECURITY.md).
What belongs here is a credential that ends up somewhere it should not:

- the session token and the NATS `.creds` files that it writes to disk;
- secrets in the output, or in a workspace that `stone pull` writes and people
  commit to git.
