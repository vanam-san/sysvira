# Instructions

How to install Sysvira, watch one computer, and connect several to a hub. The pictures show the built-in sample data.

- [Install](#install)
- [Watch this computer](#watch-this-computer)
- [Set up a hub](#set-up-a-hub)
- [Open the hub](#open-the-hub)
- [Add an agent](#add-an-agent)
- [Use the hub](#use-the-hub)
- [Change what an agent shares](#change-what-an-agent-shares)
- [Update](#update)
- [Uninstall](#uninstall)
- [Problems](#problems)

## Install

Download the file for your system from the [releases page](https://github.com/vanam-san/sysvira/releases/latest).

**Windows 10 or 11.** Run `sysvira-VERSION-windows-amd64-setup.exe`. The file isn't signed, so SmartScreen may warn: choose **More info**, then **Run anyway**. To check the file first, compare its SHA-256 checksum with the one in `SHA256SUMS`:

```powershell
Get-FileHash .\sysvira-VERSION-windows-amd64-setup.exe
```

The installer asks what the computer should do. To watch only this computer, keep **Only monitor this computer**.

<img alt="The installer asks for the role: only monitor this computer, hub or agent" src="docs/screenshots/installer-role.png" width="580">

**Ubuntu 24.04 or newer**

```sh
sudo apt install ./sysvira-VERSION-linux-amd64.deb
```

**Fedora**

```sh
sudo dnf install ./sysvira-VERSION-linux-amd64.rpm
```

A Linux computer without a desktop needs only the smaller `sysvira-server` package. It has the terminal app, the hub and the agent.

## Watch this computer

Open Sysvira from the Start menu or your app list. Each screen in the left menu answers one question:

| Screen | Use it to |
| --- | --- |
| Overview | See CPU, memory, network and disk at a glance |
| Processes | Find what is busy, and open a process for its threads, files and connections |
| Disk | See what fills a folder or drive |
| Network | See which program talks to which address |
| Alerts | See what needs attention, and acknowledge it |
| Events | Look back at what changed |
| Startup | See what starts by itself, services and scheduled tasks |
| Settings | Change the theme, alert limits, tray and notifications |

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/overview-dark.png">
  <img alt="Overview with charts for CPU, memory, network and disk" src="docs/screenshots/overview-light.png">
</picture>

Press <kbd>Ctrl</kbd>+<kbd>K</kbd> to find any screen, action or process. In a terminal, run `sysvira` for the same readings.

## Set up a hub

One computer can be a **hub** that shows the others, which are **agents**. Choose a computer that stays on, and keep it on your own network or VPN. A hub isn't meant to face the internet.

**On Windows**

1. Run the installer and choose **Hub**.
2. Enter the address that other computers use to reach this one: its name or its IP address. An IP address that changes would cut the agents off, so reserve it in your router.
3. Choose a name and a password of at least 12 characters.
4. Tick the firewall box if other computers will connect. It opens this one port on private networks only.
5. Approve the Windows prompt. On the last page, keep **Open the hub in Sysvira** ticked.

<img alt="The installer's hub page with address, port, administrator name, password and the firewall choice" src="docs/screenshots/installer-hub.png" width="580">

**On Linux**, run this and answer the same questions:

```sh
sudo sysvira setup --hub
```

If a firewall is on, open the port yourself. On Fedora:

```sh
sudo firewall-cmd --permanent --add-port=8443/tcp && sudo firewall-cmd --reload
```

On Ubuntu:

```sh
sudo ufw allow 8443/tcp
```

## Open the hub

In Sysvira, choose **Hub** at the top of the left menu.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-connect-dark.png">
  <img alt="Connect to a hub: the one found on this computer, or another address" src="docs/screenshots/app-connect-light.png">
</picture>

- **The hub runs on this computer:** Sysvira finds it. Choose **Connect** and sign in.
- **The hub runs on another computer:** enter its address and port. Compare the fingerprint with the one that setup printed, or the one under Settings on the hub. If they're the same, choose **They match**. You do this once.

You stay signed in until you quit Sysvira. The app never stores your password.

**From a phone or another browser**, open `https://ADDRESS:8443`. The browser warns the first time, because the hub made its own certificate.

## Add an agent

**1. Create a key.** On the hub, open **Agents** and choose **Create a key**. Copy it now, because it's shown only once. It works for one computer and one hour unless you choose more.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/hub-key-made-dark.png">
  <img alt="A new key with a copy button and what to do on the other computer" src="docs/screenshots/hub-key-made-light.png">
</picture>

**2. Set up the other computer.** On Windows, run the installer, choose **Agent**, paste the key and tick what this computer may share.

<img alt="The installer's agent page with the key and what to share" src="docs/screenshots/installer-agent.png" width="580">

On Linux, run this and paste the key when it asks:

```sh
sudo sysvira setup --agent
```

If two computers have the same name, add `--name` with a different one.

**3. Accept it.** The hub shows who wants to connect. Compare the six-digit code with the one on the agent, and choose **Accept** only if they're the same. Nothing is sent before that.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-request-dark.png">
  <img alt="A request to connect with its code and the buttons Accept, Reject and Decide later" src="docs/screenshots/app-request-light.png">
</picture>

The machine may show as offline for a few seconds, until its first readings arrive.

## Use the hub

**Machines** shows every computer and what needs attention.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-machines-dark.png">
  <img alt="All machines with their CPU, memory, disk and open alerts" src="docs/screenshots/app-machines-light.png">
</picture>

Choose one for its graphs over 1 hour to 30 days, split by app if the agent shares app names. The other tabs show live processes, connections, containers, services and events.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-machine-dark.png">
  <img alt="One machine with stacked graphs of CPU and memory by app" src="docs/screenshots/app-machine-light.png">
</picture>

**Alerts** are open, acknowledged or resolved. Acknowledging stops the reminders, and an alert resolves by itself when the reading is normal again. **Rules** changes the limits for all machines or for one. **Send a test alert** shows whether notifications reach you.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-alerts-dark.png">
  <img alt="Alerts on every machine with buttons to acknowledge them" src="docs/screenshots/app-alerts-light.png">
</picture>

**Settings** has the notifications, how long history is kept, and the people who can sign in. Each person can see, also acknowledge, or change everything.

## Change what an agent shares

Only an administrator of the agent decides this. The hub can't change it. CPU, memory, disk, network and sensor readings are always sent. Command lines and file names never are.

On Linux, list everything that it should share:

```sh
sudo sysvira agent share events,services,apps,connections,containers
```

On Windows, use the hub card under **Settings** in Sysvira, or run this in an administrator's PowerShell:

```powershell
& "$env:ProgramFiles\Sysvira\sysvira.exe" agent share events,services,apps,connections,containers
```

Leave out what you don't want to share, or use `none`.

## Update

Install the new version over the old one. Keys, settings and history stay.

- **Windows:** quit Sysvira, also in the tray, run the new installer and keep **Update and keep the current role**.
- **Linux:** install the new package with the same command as before. It restarts the hub or agent.

Update the hub and its agents on each computer. The hub can't do it for them.

## Uninstall

**Windows.** Quit Sysvira, also in the tray. If this computer is a hub or agent and you also want to delete its data for good, run this first:

```powershell
Start-Process "$env:LOCALAPPDATA\Programs\Sysvira\sysvira.exe" -Verb RunAs -Wait -ArgumentList "setup --remove --forget"
```

Then uninstall Sysvira in Windows Settings under **Apps**. If it asks about a hub or agent, choose **Yes** to remove the service.

**Linux.** To delete the data of a hub or agent for good, run this first:

```sh
sudo sysvira setup --remove --forget
```

Then remove the package that you installed, `sysvira` or `sysvira-server`:

```sh
sudo apt remove sysvira
```

```sh
sudo dnf remove sysvira
```

Without the first step, the data stays in `/var/lib/sysvira` or `C:\ProgramData\Sysvira`. Your personal settings are in `~/.config/vanam/sysvira` or `%AppData%\vanam\sysvira`.

## Problems

| What you see | What to do |
| --- | --- |
| **The hub isn't answering** | Check that the hub's computer is on, that the address and port are right, and that its firewall allows the port. |
| **This isn't the hub you trusted** | The hub was installed again, or another computer uses its address. Forget the hub and connect again only if you know why it changed. |
| **The codes are different** | Reject the request. Then create a new key and try again. |
| **The key doesn't work** | It expired or was used. Create a new one and copy all of it, from `svk_` to the end. |
| **A machine is offline** | On that computer, run `sysvira agent status`. On Windows, look at the hub card in Settings. |
| **Processes or Network says it isn't shared** | [Change what the agent shares](#change-what-an-agent-shares). |
| **You forgot the hub's password** | On the hub, run `sudo sysvira hub password NAME`. It prints a link for a new one. |
| **The window doesn't come back** | Your desktop may have no tray. Start Sysvira again. |

**Linux in WSL**

- Windows stops a Linux system that nothing uses, and then its agent is offline.
- Use only one agent for each Windows computer. Linux systems in WSL share their service groups, so two agents can hold each other up when one restarts or is removed.

Something else? [Ask or report it](SUPPORT.md).
