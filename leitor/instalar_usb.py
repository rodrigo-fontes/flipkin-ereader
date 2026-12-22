"""Instala o executável de um pacote do FlipKin Reader em um Kindle por USB."""

import argparse
import hashlib
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile


def checksum(path):
    digest = hashlib.sha256()
    with path.open("rb") as source:
        for block in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def copy_verified(source, target, expected, mode):
    with tempfile.NamedTemporaryFile(dir=target.parent, prefix=".leitor-", delete=False) as output:
        temporary = Path(output.name)
        try:
            with source.open("rb") as original:
                shutil.copyfileobj(original, output)
            os.fchmod(output.fileno(), mode)
            output.flush()
            os.fsync(output.fileno())
            if checksum(temporary) != expected:
                raise ValueError(f"A cópia de {source.name} não confere.")
            os.replace(temporary, target)
        finally:
            temporary.unlink(missing_ok=True)


def install_reader(package, volume, allow_local=False):
    mode_file = package / "leitor.modo"
    try:
        mode = mode_file.read_text(encoding="ascii").strip()
    except FileNotFoundError:
        mode = "legado"
    if mode not in ("integrado", "local", "legado"):
        raise ValueError("Modo de integração inválido no pacote.")
    if mode != "integrado" and not allow_local:
        raise ValueError("Pacote local ou antigo sem modo confirmado. Use --aceitar-local apenas para teste.")
    source = package / "leitor"
    manifest = package / "leitor.sha256"
    expected = manifest.read_text(encoding="ascii").strip()
    if not re.fullmatch(r"[0-9a-f]{64}", expected) or checksum(source) != expected:
        raise ValueError("O executável do pacote não confere com leitor.sha256.")

    extensions = volume / "extensions"
    extension = extensions / "flipkin-reader"
    installed = extension / "leitor"
    if any(path.is_symlink() for path in (extensions, extension, installed)) or not installed.is_file():
        raise ValueError("Não encontrei a extensão instalada do FlipKin Reader.")

    # Evita duas cópias concorrentes para a mesma extensão.
    lock = extension / ".atualizacao-leitor"
    try:
        lock.mkdir()
    except FileExistsError as error:
        raise ValueError("Já existe uma atualização em andamento neste Kindle.") from error
    try:
        previous = checksum(installed)
        if previous == expected:
            return None
        backup = extension / f"leitor.backup-{previous[:12]}"
        mode = installed.stat().st_mode & 0o777
        if backup.is_symlink():
            raise ValueError("O caminho do backup não é um arquivo local.")
        if not backup.exists():
            copy_verified(installed, backup, previous, mode)
        if checksum(backup) != previous:
            raise ValueError("O backup existente não confere com o executável instalado.")
        copy_verified(source, installed, expected, mode)
        if checksum(installed) != expected:
            raise ValueError(f"A instalação não confere. A cópia anterior está em {backup}.")
        return backup
    finally:
        lock.rmdir()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pacote", type=Path, help="pasta gerada por empacotar.sh")
    parser.add_argument("volume", type=Path, help="ponto de montagem do Kindle")
    parser.add_argument("--aceitar-local", action="store_true", help="permite um pacote local ou antigo sem modo confirmado")
    options = parser.parse_args()
    try:
        volume = options.volume.resolve(strict=True)
        if not volume.is_mount() or volume == Path(volume.anchor):
            raise ValueError("Indique o volume montado do Kindle.")
        backup = install_reader(options.pacote, volume, allow_local=options.aceitar_local)
    except (OSError, UnicodeError, ValueError) as error:
        print(error, file=sys.stderr)
        return 1
    if backup is None:
        print("O executável já corresponde ao pacote.")
    else:
        print(f"Executável do FlipKin Reader conferido. Backup em {backup}.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
