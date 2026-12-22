import hashlib
import os
from pathlib import Path
import sys
import subprocess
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
        (self.package / "leitor.modo").write_text("integrado\n", encoding="ascii")
        (self.package / "leitor.sha256").write_text(
            hashlib.sha256(b"novo executavel").hexdigest() + "\n", encoding="ascii"
        )

    def test_install_keeps_backup_and_position(self):
        backup = install_reader(self.package, self.volume)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")
        self.assertEqual(self.installed.stat().st_mode & 0o777, 0o711)
        self.assertEqual(self.position.read_bytes(), b"pagina salva")
        self.assertIsNone(install_reader(self.package, self.volume))
        self.assertEqual(len(list(self.extension.glob("leitor.backup-*"))), 1)

    def test_invalid_package_leaves_the_installation_intact(self):
        (self.package / "leitor").write_bytes(b"incorreto")
        with self.assertRaisesRegex(ValueError, "não confere"):
            install_reader(self.package, self.volume)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse(list(self.extension.glob("leitor.backup-*")))

    def test_local_package_needs_explicit_acceptance(self):
        (self.package / "leitor.modo").write_text("local\n", encoding="ascii")
        with self.assertRaisesRegex(ValueError, "Pacote local"):
            install_reader(self.package, self.volume)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertIsNotNone(install_reader(self.package, self.volume, allow_local=True))

    def test_legacy_package_can_still_be_installed_explicitly(self):
        (self.package / "leitor.modo").unlink()
        with self.assertRaisesRegex(ValueError, "sem modo confirmado"):
            install_reader(self.package, self.volume)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertIsNotNone(install_reader(self.package, self.volume, allow_local=True))

    def test_failed_replacement_can_be_retried(self):
        replace = os.replace

        def fail_installation(source, target):
            if target == self.installed:
                raise OSError("volume indisponível")
            return replace(source, target)

        with patch("instalar_usb.os.replace", side_effect=fail_installation):
            with self.assertRaises(OSError):
                install_reader(self.package, self.volume)
        self.assertEqual(self.installed.read_bytes(), b"anterior")
        self.assertFalse((self.extension / ".atualizacao-leitor").exists())
        backup = install_reader(self.package, self.volume)
        self.assertEqual(backup.read_bytes(), b"anterior")
        self.assertEqual(self.installed.read_bytes(), b"novo executavel")


class PackageModeTest(unittest.TestCase):
    def test_missing_and_conflicting_api_fail_before_writing(self):
        script = Path(__file__).resolve().parents[1] / "empacotar.sh"
        with tempfile.TemporaryDirectory() as temporary:
            for mode, api in (("integrado", ""), ("local", "https://example.invalid")):
                with self.subTest(modo=mode):
                    target = Path(temporary) / mode
                    result = subprocess.run(
                        ["sh", str(script), str(target)],
                        env={**os.environ, "FLIPKIN_READER_PACKAGE_MODE": mode,
                             "FLIPKIN_DEVICE_API": api, "FLIPKIN_READER_VERSION": "0.1.0"},
                        capture_output=True, text=True, timeout=15,
                    )
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("FLIPKIN_DEVICE_API", result.stderr)
                    self.assertFalse(target.exists())


if __name__ == "__main__":
    unittest.main()
