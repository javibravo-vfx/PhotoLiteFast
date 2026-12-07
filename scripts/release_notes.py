"""Render release notes from the version's first README.txt changelog entry."""
import argparse
import re
from pathlib import Path

def notes(source, tag):
    version = tag.removeprefix("v")
    # Full SemVer headings for new releases; V35 remains valid for v35.0.
    headings = [version]
    if re.fullmatch(r"[0-9]+\.0", version):
        headings.append(version.removesuffix(".0"))
    lines = source.splitlines()
    pattern = r"^V(?:" + "|".join(map(re.escape, headings)) + r")\s+[—–-]"
    if not lines or not re.match(pattern, lines[0]):
        raise ValueError(f"No matching changelog entry for {tag}")
    bullets = []
    for line in lines[1:]:
        if not line.strip():
            break
        if line.startswith("- "):
            bullets.append(line)
        elif line.startswith("  ") and bullets:
            bullets[-1] += " " + line.strip()
        else:
            break
    if not bullets:
        raise ValueError(f"No release changes for {tag}")
    return (
        "## What's changed\n\n" + "\n".join(bullets) +
        "\n\n## Download\n\n"
        "Windows 10/11 x64 — Portable. Extract the ZIP and run the EXE. "
        "No installation required.\n"
    )

if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("tag")
    parser.add_argument("--readme", default=str(Path(__file__).resolve().parent.parent / "docs" / "README.txt"))
    parser.add_argument("--output", default="portable-release-notes.md")
    args = parser.parse_args()
    Path(args.output).write_text(
        notes(Path(args.readme).read_text(encoding="utf-8-sig"), args.tag),
        encoding="utf-8"
    )
