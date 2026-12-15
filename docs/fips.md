# Go FIPS 140-3 mode

SOPS supports the Go cryptographic module's FIPS 140-3 modes when built with
Go 1.26 or later. Configure the mode before starting SOPS, for example:

```sh
GODEBUG=fips140=on sops encrypt --kms "$SOPS_KMS_ARN" secrets.yaml
```

When FIPS mode is enabled, SOPS uses AES-GCM with randomly generated 96-bit
nonces for newly encrypted values. Existing SOPS values remain readable.

## Strict mode and legacy values

`GODEBUG=fips140=only` rejects caller-provided GCM IVs. Historical SOPS values
use caller-provided IVs, so SOPS permits their decryption through a narrowly
scoped compatibility path by default. That path is never used to encrypt new
values.

Deployments that have migrated their files and need to disallow the legacy
read path can set:

```sh
SOPS_FIPS_LEGACY_GCM=deny GODEBUG=fips140=only sops decrypt secrets.yaml
```

This causes legacy caller-provided-IV values to fail with a migration error.

## Key backends in strict mode

The age backend is unavailable in `GODEBUG=fips140=only` mode. Use a supported
key-management service, such as AWS KMS, or run SOPS without strict enforcement
to migrate age-encrypted files.

SOPS preserves its normal PGP behavior outside strict mode. Under strict mode,
SOPS skips its in-process OpenPGP implementation and falls back to the
configured external `gpg` executable. The compliance status and algorithm
policy of that executable are managed by the deployment operator, not SOPS.
