#!/usr/bin/env python3
"""Validate release identity and render digest-pinned Compose overrides."""
import argparse
import json
import re
from pathlib import Path


def deployment_images(manifest, repository, tag, commit):
    if not re.fullmatch(r"v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?", tag):
        raise ValueError("only vX.Y.Z or vX.Y.Z-rc.N tags can deploy")
    if not re.fullmatch(r"[0-9a-f]{40}", commit):
        raise ValueError("invalid source commit")
    if manifest.get("version") != tag or manifest.get("commit") != commit:
        raise ValueError("release manifest does not match the selected tag and source commit")
    # Older final release manifests predate the prerelease field; it must match the tag.
    if manifest.get("prerelease", False) is not ("-rc." in tag):
        raise ValueError("release manifest prerelease flag does not match the tag")
    services = {}
    for service in ("backend", "frontend"):
        image = manifest.get("images", {}).get(service, {})
        base = f"ghcr.io/{repository.lower()}-{service}"
        digest = image.get("digest", "")
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
            raise ValueError(f"invalid {service} image digest")
        if image.get("tag") != f"{base}:{tag}" or image.get("pinned") != f"{base}@{digest}":
            raise ValueError(f"unexpected {service} image identity")
        services[service] = {"image": image["pinned"]}
    return {"services": services}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", required=True)
    parser.add_argument("--repository", required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()
    try:
        override = deployment_images(json.loads(Path(args.manifest).read_text()),
                                     args.repository, args.tag, args.commit)
    except (ValueError, TypeError, AttributeError) as error:
        parser.error(str(error))
    Path(args.output).write_text(json.dumps(override, indent=2) + "\n")


if __name__ == "__main__":
    main()
