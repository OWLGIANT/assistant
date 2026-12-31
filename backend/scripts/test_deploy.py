"""验证本地生产配置同步、旧配置备份和发布服务隔离。"""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


class DeployTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="assistant-deploy-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.backend = self.root / "local/backend"
        self.frontend = self.root / "local/frontend"
        self.remote = self.root / "remote"
        self.fakebin = self.root / "fakebin"
        for directory in (self.backend, self.frontend, self.remote / "backend", self.remote / "frontend", self.fakebin):
            directory.mkdir(parents=True)
        project = Path(__file__).resolve().parents[2]
        shutil.copy2(project / "backend/Makefile", self.backend / "Makefile")
        shutil.copy2(project / "backend/.dockerignore", self.backend / ".dockerignore")
        deploy = self.backend.parent / "deploy"
        deploy.mkdir()
        (deploy / "docker-compose.yml").write_text("services: {}\n")
        (self.backend / "main.go").write_text("new source\n")
        (self.backend / "cmd/server").mkdir(parents=True)
        (self.backend / "cmd/server/main.go").write_text("server entry source\n")
        (self.backend / "server").write_text("local binary\n")
        (self.backend / ".env").write_text("LOCAL_SECRET=do-not-upload\n")
        (self.backend / ".env.backup.2026").write_text("OLD_LOCAL_SECRET=do-not-upload\n")
        for name in ("uploads", "data", "logs", "eval_results", "bin"):
            (self.backend / name).mkdir()
            (self.backend / name / "local.txt").write_text("local runtime data\n")
            (self.remote / "backend" / name).mkdir()
            (self.remote / "backend" / name / "production.txt").write_text("keep production data\n")
        self.production_env = b"EMBEDDING_PROVIDER=ollama\nEMBEDDING_MODEL=bge-m3\nGIT_TAG=existing\nSECRET=production-fixture\n"
        (self.remote / ".env").write_bytes(self.production_env)
        (self.remote / "backend/.env").write_text("SERVER_BACKEND_CONFIG=keep\n")
        (self.remote / "backend/production.db").write_text("keep database\n")
        (self.remote / "backend/obsolete.go").write_text("delete obsolete source\n")
        for name in ("Dockerfile", "nginx.conf", "index.html", "vite.config.ts", "tsconfig.json", "package.json", "package-lock.json"):
            (self.frontend / name).write_text("new frontend source\n")
        for name in ("public", "src"):
            (self.frontend / name).mkdir()
            (self.frontend / name / "current.txt").write_text("new frontend source\n")
        (self.remote / "frontend/src").mkdir()
        (self.remote / "frontend/src/obsolete.ts").write_text("delete obsolete source\n")
        (self.frontend / ".env.production").write_text("VITE_API_BASE_URL=/local\n")
        (self.remote / "frontend/.env.production").write_text("VITE_API_BASE_URL=/server\n")
        self.log = self.root / "commands.log"
        self.env = dict(os.environ, PATH=str(self.fakebin) + os.pathsep + os.environ["PATH"], DEPLOY_FIXTURE_LOG=str(self.log))
        self.write_executable("ssh", """
import subprocess, sys
assert sys.argv[1] == "fixture", "No real remote host is allowed"
raise SystemExit(subprocess.call(["/bin/sh", "-c", " ".join(sys.argv[2:])]))
""")
        real_rsync = shutil.which("rsync")
        if not real_rsync:
            self.skipTest("rsync is required")
        self.write_executable("rsync", f"""
import subprocess, sys
args=[]
for value in sys.argv[1:]:
    if value.startswith("fixture:"):
        value=value[len("fixture:"):]
    args.append(value)
raise SystemExit(subprocess.call([{real_rsync!r}, *args]))
""")
        self.write_executable("docker", """
import os, sys
with open(os.environ["DEPLOY_FIXTURE_LOG"], "a") as output:
    output.write(" ".join(sys.argv[1:]) + "\\n")
""")

    def write_executable(self, name, body):
        path = self.fakebin / name
        path.write_text("#!" + sys.executable + "\n" + body)
        path.chmod(0o755)

    def run_make(self, target, *options):
        return subprocess.run(
            ["make", *options, target, "DEPLOY_HOST=fixture", "DEPLOY_DIR=" + str(self.remote),
             "GIT_COMMIT=test123", "GIT_TAG=test-release", "BUILD_TIME=test-time"],
            cwd=self.backend, env=self.env, text=True, capture_output=True, timeout=30,
        )

    def test_combined_release_syncs_config_and_preserves_data(self):
        result = self.run_make("deploy", "-j4")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual((self.remote / ".env").read_bytes(), (self.backend / ".env").read_bytes())
        backups = list(self.remote.glob(".env.backup.*"))
        self.assertEqual(len(backups), 1)
        self.assertEqual(backups[0].read_bytes(), self.production_env)
        self.assertEqual(backups[0].stat().st_mode & 0o777, 0o600)
        self.assertEqual((self.remote / ".env").stat().st_mode & 0o777, 0o600)
        self.assertEqual((self.remote / "backend/.env").read_text(), "SERVER_BACKEND_CONFIG=keep\n")
        self.assertFalse((self.remote / "backend/.env.backup.2026").exists())
        self.assertFalse((self.remote / ".env.uploaded").exists())
        self.assertEqual((self.remote / "frontend/.env.production").read_text(), "VITE_API_BASE_URL=/server\n")
        self.assertEqual((self.remote / "backend/production.db").read_text(), "keep database\n")
        for name in ("uploads", "data", "logs", "eval_results", "bin"):
            self.assertEqual((self.remote / "backend" / name / "production.txt").read_text(), "keep production data\n")
            self.assertFalse((self.remote / "backend" / name / "local.txt").exists())
        self.assertEqual((self.remote / "backend/main.go").read_text(), "new source\n")
        self.assertEqual((self.remote / "backend/cmd/server/main.go").read_text(), "server entry source\n")
        self.assertFalse((self.remote / "backend/server").exists())
        self.assertFalse((self.remote / "backend/obsolete.go").exists())
        self.assertFalse((self.remote / "frontend/src/obsolete.ts").exists())
        self.assertTrue((self.remote / "frontend/package-lock.json").exists())
        commands = self.log.read_text().splitlines()
        self.assertEqual(len(commands), 4, commands)
        self.assertEqual(commands[1], "compose up -d --no-deps --no-build backend")
        self.assertEqual(commands[2], "compose build frontend")
        self.assertEqual(commands[3], "compose up -d --no-deps --no-build frontend")
        self.assertIn("--build-arg GIT_TAG=test-release", commands[0])
        self.assertNotIn("ollama", "\n".join(commands))

    def test_frontend_release_does_not_restart_backend(self):
        result = self.run_make("deploy-frontend")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(self.log.read_text().splitlines(), [
            "compose build frontend", "compose up -d --no-deps --no-build frontend",
        ])
        self.assertEqual((self.remote / ".env").read_bytes(), self.production_env)

    def test_missing_local_environment_stops_before_sync(self):
        (self.backend / ".env").unlink()
        result = self.run_make("deploy-backend")
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(self.log.exists())
        self.assertFalse((self.remote / "backend/main.go").exists())
        self.assertEqual((self.remote / ".env").read_bytes(), self.production_env)


if __name__ == "__main__":
    unittest.main()
