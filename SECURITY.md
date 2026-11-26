# Security policy

## Reporting a vulnerability

Do not open a public issue for a vulnerability.

Report it by email to security@ostrakon.dev, or through GitHub's private vulnerability reporting
(Security tab, "Report a vulnerability"). Use whichever you prefer.

TODO(human): the channel above holds once the mailbox exists and private vulnerability reporting
is enabled. Create and test the mailbox, enable private vulnerability reporting on the 3 repos.

Useful in a report:

- what you found and the component (API, web app, Docker setup)
- steps to reproduce, or a proof of concept
- the version or commit you tested
- the impact as you understand it

Do not include real credentials or other people's data.

## What to expect

I maintain Ostrakon alone, so everything here is best effort.

- A reply once I have read it, no promised delay.
- A fix when the report is valid, in the order the severity and my time allow.
- Credit in the release notes if you want it, nothing public without your agreement.

No bug bounty.

## Scope

In scope: the code in this repo, and the default Docker setup in `docker/`.

Out of scope:

- Your own deployment (servers, network, DNS, reverse proxy, secrets). There is no hosted offer, so
  the infrastructure around the code is yours. A vulnerability in the code or in the default Docker
  setup is in scope wherever you found it.
- Third-party dependencies. Report those upstream.
- Denial of service by raw traffic volume.

## Supported versions

The project is early. Fixes land on the main branch; there are no maintained release branches.
