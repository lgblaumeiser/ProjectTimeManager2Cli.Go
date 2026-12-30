#!/usr/bin/env python3

import struct
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path


PROGRAM_PATHS = {
    "ptm": "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go",
    "ptm-convert": "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/cmd/ptm-convert",
}


def valid_elf(data, machine):
    header = struct.Struct("<16sHHIQQQIHHHHHH")
    program = struct.Struct("<IIQQQQQQ")
    if len(data) < header.size:
        return False
    ident, kind, arch, version, entry, offset, _, _, size, program_size, count, _, _, _ = header.unpack_from(data)
    if (ident[:7] != b"\x7fELF\x02\x01\x01" or kind not in (2, 3) or arch != machine
            or version != 1 or size != header.size or program_size != program.size
            or not count or offset + count * program_size > len(data)):
        return False
    executable = False
    for index in range(count):
        segment, flags, file_offset, address, _, file_size, memory_size, _ = program.unpack_from(data, offset + index * program_size)
        if segment == 1:
            if file_offset + file_size > len(data) or file_size > memory_size:
                return False
            if flags & 1 and address <= entry < address + memory_size:
                executable = True
    return executable


def valid_macho(data):
    header = struct.Struct("<IiiIIIII")
    if len(data) < header.size:
        return False
    magic, cpu, _, kind, count, commands_size, _, _ = header.unpack_from(data)
    if magic != 0xFEEDFACF or cpu != 0x0100000C or kind != 2 or not count:
        return False
    end = header.size + commands_size
    if end > len(data):
        return False
    offset = header.size
    executable = False
    for _ in range(count):
        if offset + 8 > end:
            return False
        command, size = struct.unpack_from("<II", data, offset)
        if size < 8 or offset + size > end:
            return False
        if command == 0x19:
            if size < 72:
                return False
            file_offset, file_size = struct.unpack_from("<QQ", data, offset + 40)
            protection = struct.unpack_from("<I", data, offset + 60)[0]
            if file_offset + file_size > len(data):
                return False
            executable |= bool(protection & 4 and file_size)
        offset += size
    return offset == end and executable


def verify(archive, target):
    with tempfile.TemporaryDirectory() as directory, tarfile.open(archive, "r:gz") as tar:
        members = tar.getmembers()
        if sorted(member.name for member in members) != ["ptm", "ptm-convert"]:
            raise ValueError("archive must contain exactly ptm and ptm-convert")
        for member in members:
            if not member.isfile() or not member.mode & 0o111:
                raise ValueError(f"{member.name} must be a regular executable file")
            data = tar.extractfile(member).read()
            valid = (valid_elf(data, 62) if target == "linux-amd64" else
                     valid_elf(data, 183) if target == "linux-arm64" else
                     valid_macho(data) if target == "darwin-arm64" else False)
            if not valid:
                raise ValueError(f"{member.name} is not a valid executable for {target}")
            binary = Path(directory) / member.name
            binary.write_bytes(data)
            result = subprocess.run(["go", "version", "-m", str(binary)], capture_output=True, text=True, check=False)
            paths = [line.removeprefix("\tpath\t") for line in result.stdout.splitlines() if line.startswith("\tpath\t")]
            if result.returncode != 0 or paths != [PROGRAM_PATHS[member.name]]:
                raise ValueError(f"{member.name} has incorrect or missing Go program identity")


if __name__ == "__main__":
    try:
        if len(sys.argv) != 3:
            raise ValueError("usage: verify-release-binaries.py ARCHIVE TARGET")
        verify(sys.argv[1], sys.argv[2])
    except (OSError, EOFError, ValueError, tarfile.TarError, struct.error) as error:
        sys.exit(f"Invalid release archive: {error}")