#!/usr/bin/env python3
"""Đồng bộ dự án sang hai remote GitHub.

- Nhánh main (toàn bộ dự án) đẩy lên remote itdoanh, commit đứng tên itdoanh.
- Nhánh public (cây đã loại EXCLUDED_PATHS) đẩy lên remote apexfintech, đứng tên apexfintech.

Nhánh public không sao chép lịch sử main. Mỗi lần đồng bộ tạo một commit mới,
cha là commit public trước đó. Nhờ vậy lịch sử chứa file AI không bị lộ.

Cách dùng:
    python scripts/sync_remotes.py --dry-run   # chỉ hiển thị, không tạo commit, không đẩy
    python scripts/sync_remotes.py             # thực hiện đồng bộ thật
"""

from __future__ import annotations

import argparse
import os
import subprocess
import sys
import tempfile
from pathlib import Path

# Đường dẫn không được đưa lên remote apexfintech. Đây là nguồn duy nhất.
# Khi thêm file AI ở chỗ khác, thêm vào đây và ghi vào nhật ký.
EXCLUDED_PATHS = [
    ".ai",
    ".cursor",
    "AGENTS.md",
    "docs/PENDING-QUESTIONS.md",
    "docs/PENDING-QUESTIONS-DE-XUAT.md",
    # Đặc tả gốc của hệ thống. Chỉ nằm ở remote itdoanh, không đẩy lên
    # apexfintech.
    "yeucau.md",
]

SOURCE_BRANCH = "main"
PUBLIC_BRANCH = "public"

REMOTES = {
    "itdoanh": {
        "url": "https://github.com/itdoanh/apexcrm.git",
        "name": "itdoanh",
        "email": "157219955+itdoanh@users.noreply.github.com",
        "push": f"{SOURCE_BRANCH}:{SOURCE_BRANCH}",
    },
    "apexfintech": {
        "url": "https://github.com/apexfintech/crm.git",
        "name": "apexfintech",
        "email": "apexfintech@users.noreply.github.com",
        "push": f"{PUBLIC_BRANCH}:{SOURCE_BRANCH}",
    },
}


class SyncError(RuntimeError):
    pass


def git(args: list[str], env: dict[str, str] | None = None, check: bool = True) -> str:
    """Chạy lệnh git và trả về stdout. Lỗi được báo bằng tiếng Việt."""
    result = subprocess.run(
        ["git", *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        env=env,
    )
    if check and result.returncode != 0:
        raise SyncError(
            f"Lệnh git thất bại: git {' '.join(args)}\n{result.stderr.strip()}"
        )
    return result.stdout


def ensure_remotes() -> None:
    """Kiểm tra remote tồn tại và đúng URL. Không tự đổi URL đã có."""
    existing = {
        line.split()[0]: line.split()[1]
        for line in git(["remote", "-v"]).splitlines()
        if "(fetch)" in line
    }
    for name, cfg in REMOTES.items():
        if name not in existing:
            git(["remote", "add", name, cfg["url"]])
            print(f"Đã thêm remote {name} -> {cfg['url']}")
        elif existing[name] != cfg["url"]:
            raise SyncError(
                f"Remote {name} đang trỏ tới {existing[name]}, khác với {cfg['url']}. "
                "Dừng lại để bạn xác nhận, script không tự đổi URL."
            )


def check_clean_tree() -> None:
    status = git(["status", "--porcelain"]).strip()
    if status:
        raise SyncError(
            "Còn thay đổi chưa commit. Commit xong rồi mới đồng bộ:\n" + status
        )


def check_author_identity() -> None:
    """Mọi commit mới trên main, chưa có trên remote itdoanh, phải đứng tên itdoanh."""
    if not git(["rev-parse", "--verify", "--quiet", SOURCE_BRANCH], check=False).strip():
        return  # chưa có commit nào trên main
    range_args = [SOURCE_BRANCH, "--not", "--remotes=itdoanh"]
    authors = git(["log", "--format=%an <%ae>", *range_args]).splitlines()
    bad = sorted({a for a in authors if a and not a.startswith("itdoanh <")})
    if bad:
        raise SyncError(
            "Có commit trên main không đứng tên itdoanh: "
            + ", ".join(bad)
            + ". Sửa danh tính trước khi đẩy (git rebase --exec ... sau khi bạn duyệt)."
        )


def build_filtered_tree(source_commit: str) -> str:
    """Tạo tree của source_commit đã loại EXCLUDED_PATHS, không đụng working tree."""
    fd, index_path = tempfile.mkstemp(prefix="apex-index-")
    os.close(fd)
    os.unlink(index_path)  # git tự tạo index mới
    env = {**os.environ, "GIT_INDEX_FILE": index_path}
    try:
        git(["read-tree", source_commit], env=env)
        for path in EXCLUDED_PATHS:
            git(["rm", "--cached", "-r", "-q", "--ignore-unmatch", "--", path], env=env)
        tree = git(["write-tree"], env=env).strip()
    finally:
        if os.path.exists(index_path):
            os.unlink(index_path)

    leaked = [
        p
        for p in git(["ls-tree", "-r", "--name-only", tree]).splitlines()
        if any(p == ex or p.startswith(ex + "/") for ex in EXCLUDED_PATHS)
    ]
    if leaked:
        raise SyncError("Cây đã lọc vẫn còn file bị loại: " + ", ".join(leaked))
    return tree


def list_filtered_files(tree: str) -> list[str]:
    return git(["ls-tree", "-r", "--name-only", tree]).splitlines()


def make_public_commit(tree: str, source_commit: str) -> str | None:
    """Tạo commit public mới. Trả về None nếu nội dung không đổi."""
    current = git(["rev-parse", "--verify", "--quiet", f"refs/heads/{PUBLIC_BRANCH}"], check=False).strip()
    if current:
        current_tree = git(["rev-parse", f"{current}^{{tree}}"]).strip()
        if current_tree == tree:
            return None

    subject = git(["log", "-1", "--format=%s", source_commit]).strip()
    short = git(["rev-parse", "--short", source_commit]).strip()
    message = f"Đồng bộ từ main ({short}): {subject}\n"

    cfg = REMOTES["apexfintech"]
    env = {
        **os.environ,
        "GIT_AUTHOR_NAME": cfg["name"],
        "GIT_AUTHOR_EMAIL": cfg["email"],
        "GIT_COMMITTER_NAME": cfg["name"],
        "GIT_COMMITTER_EMAIL": cfg["email"],
    }
    fd, msg_path = tempfile.mkstemp(prefix="apex-msg-", suffix=".txt")
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as f:
            f.write(message)
        args = ["commit-tree", tree, "-F", msg_path]
        if current:
            args += ["-p", current]
        commit = git(args, env=env).strip()
    finally:
        os.unlink(msg_path)

    git(["update-ref", f"refs/heads/{PUBLIC_BRANCH}", commit])
    return commit


def push(remote: str) -> None:
    cfg = REMOTES[remote]
    git(["push", remote, cfg["push"]])
    print(f"Đã đẩy {cfg['push']} lên remote {remote}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--dry-run", action="store_true", help="Chỉ hiển thị, không tạo commit, không đẩy")
    args = parser.parse_args()

    # Console Windows mặc định cp1252 sẽ làm vỡ chữ tiếng Việt. Ép UTF-8 cho stdout/stderr.
    sys.stdout.reconfigure(encoding="utf-8")
    sys.stderr.reconfigure(encoding="utf-8")

    os.chdir(Path(__file__).resolve().parent.parent)
    try:
        ensure_remotes()
        check_clean_tree()
        check_author_identity()

        source_commit = git(["rev-parse", SOURCE_BRANCH]).strip()
        tree = build_filtered_tree(source_commit)
        files = list_filtered_files(tree)
        print(f"Cây đưa lên apexfintech: {len(files)} file (đã loại {', '.join(EXCLUDED_PATHS)})")

        if args.dry_run:
            print("Chế độ --dry-run: không tạo commit, không đẩy. Danh sách file:")
            for f in files:
                print("  " + f)
            return 0

        new_commit = make_public_commit(tree, source_commit)
        if new_commit:
            print(f"Đã tạo commit public {new_commit[:10]}")
        else:
            print("Nội dung public không đổi so với lần trước, không tạo commit mới")

        push("itdoanh")
        push("apexfintech")
        return 0
    except SyncError as exc:
        print(f"LỖI: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
