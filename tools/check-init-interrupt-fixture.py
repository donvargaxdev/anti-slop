"""Send SIGINT after init starts its TypeScript lock resolver."""

import json
import os
import selectors
import signal
import subprocess
import sys
from pathlib import Path


def interrupt(directory):
    project = directory / "project"
    project.mkdir()
    (project / "index.ts").write_text("export {}\n")
    ready = directory / "ready"
    os.mkfifo(ready)
    tool = directory / "mise"
    tool.write_text('#!/bin/sh\nprintf x > "$INIT_FIXTURE_READY"\nexec sleep 30\n')
    tool.chmod(0o700)
    env = dict(os.environ, PATH=f"{directory}{os.pathsep}{os.environ['PATH']}",
               INIT_FIXTURE_READY=str(ready))
    with subprocess.Popen([directory / "anti-slop", "init", "--json"],
                          cwd=project, env=env, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, text=True) as command:
        pipe = os.open(ready, os.O_RDONLY | os.O_NONBLOCK)
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(pipe, selectors.EVENT_READ)
                selector.register(command.stdout, selectors.EVENT_READ)
                events = selector.select(timeout=5)
                if any(key.fileobj == pipe for key, _ in events):
                    command.send_signal(signal.SIGINT)
                elif not events:
                    raise TimeoutError("init did not reach the lock resolver")
            stdout, stderr = command.communicate(timeout=5)
        finally:
            os.close(pipe)
            if command.poll() is None:
                command.kill()
    if command.returncode == 81:
        sys.exit(81)
    assert command.returncode == 130, (command.returncode, stdout, stderr)
    assert not stderr, stderr
    assert [item["rule"] for item in json.loads(stdout)["problems"]] == ["interrupted"]
    assert not (project / "mise.toml").exists()


interrupt(Path(sys.argv[1]).resolve())
