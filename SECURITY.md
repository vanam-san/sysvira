# Security

Please report vulnerabilities privately through [GitHub security advisories](https://github.com/vanam-san/sysvira/security/advisories/new), not in a public issue. Include the version, your system and the steps to reproduce the problem. Only the latest release gets fixes.

Sysvira runs with your own rights, only reads, and opens no network port unless you set up a hub.

- **Hub.** Listens on one port with TLS and its own certificate authority. Passwords, keys and sessions are stored only as hashes.
- **Hub in the desktop app.** The app talks only to the hub that you confirmed and checks its identity at every connection. The sign-in stays in memory until you quit. The password is never stored.
- **Agent.** Runs as a service so it can see every process. It connects out to one hub, checks that hub's identity against the key you pasted, and opens no port. The hub can ask for readings but can't change anything. Command lines and file names are never sent.

Useful reports include ways to make it write outside its own folder, run something unexpected, reveal command lines without being asked, put personal details in a report, connect an agent without approval, read what an agent doesn't share, or use the hub without signing in.
