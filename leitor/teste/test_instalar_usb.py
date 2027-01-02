import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from instalar_usb import install_reader


class InstallReaderTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name)
        self.package = root / "pacote"
        self.package.mkdir()
        self.volume = root / "kindle"
        self.extension = self.volume / "extensions" / "flipkin-reader"
        self.extension.mkdir(parents=True)
        self.installed = self.extension / "leitor"
        self.installed.write_bytes(b"anterior")
        self.installed.chmod(0o711)
        self.position = self.extension / "posicao"
        self.position.write_bytes(b"pagina salva")
        (self.package / "leitor").write_bytes(b"novo executavel")
        (self.package / "leitor.modo").write_text("local\n", encoding="ascii")
        (self.package / "leitor.sha256").write_text(
            hashlib.sha256(b"novo executavel").hexdigest() + "\n", encoding="ascii"
        )

    def test_install_keeps_backup_and_position(self):
        backup = install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")
        self.assertEqual(self.installed.stat().st_mode & 0o777, 0o711)
        self.assertEqual(self.position.read_bytes(), b"pagina salva")
        self.assertIsNone(install_reader(self.package, self.volume, accept_local=True))
        self.assertEqual(len(list(self.extension.glob("leitor.backup-*"))), 1)

    def test_integrated_package_installs_without_local_flag(self):
        (self.package / "leitor.modo").write_text("integrado\n", encoding="ascii")
        backup = install_reader(self.package, self.volume)
        self.assertIsNotNone(backup)
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")

    def test_local_requires_explicit_acceptance(self):
        with self.assertRaisesRegex(ValueError, "--aceitar-local"):
            install_reader(self.package, self.volume)

    def test_invalid_package_leaves_the_installation_intact(self):
        (self.package / "leitor").write_bytes(b"incorreto")
        with self.assertRaisesRegex(ValueError, "não confere"):
            install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse(list(self.extension.glob("leitor.backup-*")))

    def test_failed_replacement_can_be_retried(self):
        replace = os.replace

        def fail_installation(source, target):
            if target == self.installed:
                raise OSError("volume indisponível")
            return replace(source, target)

        with patch("instalar_usb.os.replace", side_effect=fail_installation):
            with self.assertRaises(OSError):
                install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse((self.extension / ".atualizacao-leitor").exists())
        backup = install_reader(self.package, self.volume, accept_local=True)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")


class PackageModeTest(unittest.TestCase):
    def test_empacotar_validates_mode_and_cleans_stale_metadata(self):
        leitor_dir = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            # 1. Conflito entre modo explícito e FLIPKIN_DEVICE_API falha antes de gravar manifesto.
            for mode, api in (("integrado", ""), ("local", "https://teste.invalid/api/v1")):
                with self.subTest(modo=mode):
                    target = root / f"conflito-{mode}"
                    result = subprocess.run(
                        ["sh", "empacotar.sh", str(target), "--modo", mode],
                        cwd=leitor_dir,
                        env={
                            **os.environ,
                            "FLIPKIN_READER_VERSION": "1.2.3456",
                            "FLIPKIN_DEVICE_API": api,
                        },
                        capture_output=True,
                        text=True,
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("FLIPKIN_DEVICE_API", result.stderr)
                    self.assertFalse((target / "leitor.modo").exists())
                    self.assertFalse((target / "leitor.sha256").exists())

            # 2. Reaproveitar pasta com metadados antigos e falhar antes do fim não deixa modo/sha256 válidos.
            reused = root / "reaproveitado"
            reused.mkdir()
            (reused / "leitor").write_bytes(b"binario antigo")
            (reused / "leitor.modo").write_text("integrado\n", encoding="ascii")
            (reused / "leitor.sha256").write_text(
                hashlib.sha256(b"binario antigo").hexdigest() + "\n", encoding="ascii"
            )
            failed = subprocess.run(
                ["sh", "empacotar.sh", str(reused), "--modo", "local"],
                cwd=leitor_dir,
                env={
                    **os.environ,
                    "FLIPKIN_READER_VERSION": "versao-invalida",
                    "FLIPKIN_DEVICE_API": "",
                },
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(failed.returncode, 0)
            self.assertFalse((reused / "leitor.modo").exists())
            self.assertFalse((reused / "leitor.sha256").exists())


            # 3. Se empacotar.sh falhar depois de go build (p.ex. gerar_epub.py falha),
            # a pasta reaproveitada não pode ficar com leitor.modo/leitor.sha256 do build anterior.
            midfail = root / "falha-meio"
            midfail.mkdir()
            (midfail / "leitor.modo").write_text("integrado\n", encoding="ascii")
            (midfail / "leitor.sha256").write_text("0" * 64 + "\n", encoding="ascii")
            fake_bin = root / "fake-bin"
            fake_bin.mkdir()
            # Wrapper para python3 que falha somente em gerar_epub.py, permitindo PYBUILD e go build rodarem.
            real_python = sys.executable
            wrapper = fake_bin / "python3"
            wrapper.write_text(
                f'#!/bin/sh\nif [ "$1" = "teste/gerar_epub.py" ]; then exit 1; fi\nexec "{real_python}" "$@"\n',
                encoding="ascii",
            )
            wrapper.chmod(0o755)
            mid_result = subprocess.run(
                ["sh", "empacotar.sh", str(midfail), "--modo", "local"],
                cwd=leitor_dir,
                env={
                    **os.environ,
                    "PATH": f"{fake_bin}:{os.environ.get('PATH', '')}",
                    "FLIPKIN_READER_VERSION": "1.2.3456",
                    "FLIPKIN_DEVICE_API": "",
                },
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(mid_result.returncode, 0)
            self.assertTrue((midfail / "leitor").exists())
            self.assertFalse((midfail / "leitor.modo").exists())
            self.assertFalse((midfail / "leitor.sha256").exists())


if __name__ == "__main__":
    unittest.main()
