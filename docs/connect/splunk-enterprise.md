---
title: Set up trust with your search head
parent: Connect Splunk
nav_order: 3
description: "Make AI tier accept requests from your existing Splunk Enterprise search head."
---

# Set up trust with your search head

AI tier accepts requests only from Splunk deployments it trusts. This page sets up that trust for the Splunk Enterprise search head you already run. If you only use the optional in-cluster Splunk for testing, the installer has already configured it.

## How trust works

Splunk Enterprise signs a token for each request it sends to AI tier. Each token names the Splunk deployment that signed it. That name is the token's **[issuer](../reference/glossary.md#issuer)**, the `issuer_uri` in the search head's `authentication.conf`. AI tier checks two things before it answers:

| AI tier checks | So you need to | If it's wrong you see |
|---|---|---|
| The issuer is on its trusted list | Add the issuer to `splunk.trustedIssuers` in the AI tier configuration | `Issuer '...' is not allowed` |
| The token's signature is valid | Let AI tier reach the issuer on the Splunk management port (8089) to fetch the signing keys | 401 Unauthorized |

## Before you begin

- AI tier has an HTTPS address. See [Find your AI tier endpoints](endpoints.md).
- The search head runs a [supported Splunk Enterprise version](../reference/compatibility.md).
- You have SSH access to the search head as the user that owns the Splunk installation, and `kubectl` (or `oc`) access to the cluster.
- You know a DNS name or address for the search head that the AI tier nodes can reach. Never use `127.0.0.1` or `localhost`.

## Steps

### 1. Set the search head's issuer

On the search head, edit `$SPLUNK_HOME/etc/system/local/authentication.conf` and set the `[oauth2_settings]` stanza. Use the routable name of the search head on port 8089:

```ini
[oauth2_settings]
issuer_uri = https://splunk.example.com:8089
certFile = $SPLUNK_HOME/etc/auth/server.pem
sslPassword = <passphrase of the certificate>
```

The certificate passphrase is in the `[sslConfig]` stanza of `server.conf`. To decrypt it:

```bash
$SPLUNK_HOME/bin/splunk show-decrypted --value '<encrypted value from server.conf>'
```

### 2. Restart Splunk as the owning user

Run the restart as the user that owns `$SPLUNK_HOME`. A `sudo splunk restart` as root can exit without restarting a Splunk owned by another user.

```bash
SPLUNK_OWNER=$(stat -c '%U' "$SPLUNK_HOME")
sudo -H -u "$SPLUNK_OWNER" "$SPLUNK_HOME/bin/splunk" stop
sudo -H -u "$SPLUNK_OWNER" "$SPLUNK_HOME/bin/splunk" start --answer-yes --accept-license
"$SPLUNK_HOME/bin/splunk" btool authentication list oauth2_settings   # shows your issuer_uri
```

### 3. Check that AI tier can reach the search head

From a cluster node, such as the controller, not from your laptop:

```bash
curl -skS -o /dev/null -w '%{http_code}\n' \
  'https://splunk.example.com:8089/services/authorization/tokens-keys?output_mode=json'
```

It should print `200`. If it fails, open port 8089 from the AI tier nodes to the search head.

### 4. Add the issuer to AI tier

In your AI tier configuration file (`my-cluster-config.yaml` on k0s, or `my-openshift-cluster-config.yaml` on a Cisco AI POD), list the issuer exactly as in step 1, character for character:

```yaml
splunk:
  enabled: false        # true only if you also run the in-cluster test Splunk
  trustedIssuers:
    - https://splunk.example.com:8089
```

- **Before the install:** that's all. The installer applies it.
- **After the install:** run the same `install` command again from `tools/ai-tier-cluster-setup`. It updates the existing installation. Don't edit the AI tier ConfigMaps by hand, because the operator overwrites them.

Confirm AI tier has the issuer:

```bash
kubectl get aiplatform -n ai-platform \
  -o jsonpath='{.items[*].spec.splunkConfiguration.trustedIssuers}{"\n"}'
```

### 5. Get a fresh token

Tokens signed before the change still carry the old issuer. Log out of Splunk Web and back in before you test.

## When your issuer or certificate changes

If you rename the search head, replace its certificate, or upgrade Splunk Enterprise, repeat these steps. Splunk Enterprise upgrades can change the token format; see [Known issues](../troubleshoot/known-issues.md).

If something fails, see [Splunk connection problems](../troubleshoot/splunk-connection.md). For more detail on each error, see [External Splunk integration](https://github.com/splunk/splunk-ai-operator/blob/main/docs/ai-tier-docs/external-splunk-integration.md).

## Next step

[Set up Splunk AI Assistant](ai-assistant.md).
