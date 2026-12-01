"""Bounded machine-code checks of the leaf gate; never runs a game client."""
import struct
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch as mock_patch

import unicorn as uc
from unicorn.x86_const import *
from capstone import Cs, CS_ARCH_X86, CS_MODE_64

import patch as patch_module
from patch import build_stub, load_json, mutate, state


def f32(value):
    return struct.unpack("<f", struct.pack("<f", value))[0]


class LeafGateTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.config = load_json(Path(__file__).with_name("scale.json"))
        cls.code = build_stub(cls.config)

    def run_stub(self, skill_id, kind, value, parallel=False, caller=None, arbitrary_r15=False):
        route = self.config["parallel_writer"] if parallel else self.config
        cave = int(route["cave_va"], 16)
        code = build_stub(self.config, parallel)
        machine = uc.Uc(uc.UC_ARCH_X86, uc.UC_MODE_64)
        machine.mem_map(cave & ~0xFFF, 0x1000)
        machine.mem_write(cave, code)
        machine.mem_map(0x100000, 0x3000)
        rsp, stop = 0x101008, 0x102000
        machine.mem_write(rsp, struct.pack("<Q", stop))
        if parallel:
            machine.mem_write(rsp + route["caller_return_stack_offset"], struct.pack("<Q", caller))
        machine.reg_write(UC_X86_REG_RSP, rsp)
        machine.reg_write(UC_X86_REG_R8D, kind)
        machine.reg_write(UC_X86_REG_XMM0, int.from_bytes(struct.pack("<f", value) + bytes(12), "little"))
        nonvolatile = (UC_X86_REG_RBX, UC_X86_REG_RBP, UC_X86_REG_RSI, UC_X86_REG_RDI,
                       UC_X86_REG_R12, UC_X86_REG_R13, UC_X86_REG_R14, UC_X86_REG_R15,
                       UC_X86_REG_XMM6, UC_X86_REG_XMM7, UC_X86_REG_XMM8, UC_X86_REG_XMM9,
                       UC_X86_REG_XMM10, UC_X86_REG_XMM11, UC_X86_REG_XMM12,
                       UC_X86_REG_XMM13, UC_X86_REG_XMM14, UC_X86_REG_XMM15)
        for index, register in enumerate(nonvolatile):
            machine.reg_write(register, 0x12345000 + index)
        skill = 0x100100
        machine.reg_write(UC_X86_REG_R15 if parallel else UC_X86_REG_RDI,
                          0xDEAD000000 if arbitrary_r15 else skill)
        if parallel:
            machine.reg_write(UC_X86_REG_XMM6, int.from_bytes(struct.pack("<f", value) + bytes(12), "little"))
        encoded_id = ((skill_id + self.config["skill_id_encoding_add"]) ^ int(self.config["skill_id_xor"], 16)) & 0xFFFFFFFF
        machine.mem_write(skill + self.config["skill_id_offset"], struct.pack("<I", encoded_id))
        before = {register: machine.reg_read(register) for register in nonvolatile}
        machine.emu_start(cave, stop, count=100)
        self.assertEqual(machine.reg_read(UC_X86_REG_RIP), stop)
        self.assertEqual(machine.reg_read(UC_X86_REG_RSP), rsp + 8)
        self.assertEqual(machine.reg_read(UC_X86_REG_RCX), before[UC_X86_REG_RBX])
        self.assertEqual(machine.reg_read(UC_X86_REG_R8D), kind)
        self.assertEqual({register: machine.reg_read(register) for register in nonvolatile}, before)
        result_bits = machine.reg_read(UC_X86_REG_XMM1) & 0xFFFFFFFF
        return struct.unpack("<f", struct.pack("<I", result_bits))[0]

    def test_normal_percent_and_native_integer_precision(self):
        for skill_id in range(481, 487):
            for total in (181.0, 240.0, 288.0, 224.0, 217.0, 1810.0):
                with self.subTest(skill_id=skill_id, total=total):
                    bonus = self.run_stub(skill_id, 0, total - 100.0)
                    self.assertEqual(bonus, f32(f32(f32(total) * 0.5) - 100.0))
                    stored_percent = int(bonus) + 100
                    self.assertLess(abs(stored_percent - total * 0.5), 1.0)
        self.assertEqual(int(self.run_stub(481, 0, 81.0)) + 100, 91)

    def test_fixed_kind_is_halved_and_other_kind_preserved(self):
        for value in (0.0, 231.0, 25000.0):
            self.assertEqual(self.run_stub(481, 1, value), f32(value * 0.5))
            self.assertEqual(self.run_stub(481, 2, value), value)

    def test_active_and_neighboring_skill_ids_preserved(self):
        for skill_id in (0, 1, 480, 487, 500, -1, 0x7FFFFFFF):
            for kind in (0, 1, 2):
                self.assertEqual(self.run_stub(skill_id, kind, 81.0), 81.0)

    def test_stub_fits_assigned_leaf_slot(self):
        self.assertLessEqual(len(self.code), self.config["cave_capacity"])
        self.assertLessEqual(len(build_stub(self.config, True)), self.config["parallel_writer"]["cave_capacity"])

    def test_leaf_unwind_contract_has_no_stack_or_nonvolatile_writes(self):
        forbidden = {"call", "push", "pop", "enter", "leave"}
        nonvolatile = {"rsp", "rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"}
        nonvolatile.update(f"xmm{index}" for index in range(6, 16))
        for parallel in (False, True):
            route = self.config["parallel_writer"] if parallel else self.config
            instructions = list(Cs(CS_ARCH_X86, CS_MODE_64).disasm(
                build_stub(self.config, parallel)[:-8], int(route["cave_va"], 16)))
            for instruction in instructions:
                self.assertNotIn(instruction.mnemonic, forbidden)
                if instruction.mnemonic != "ret":
                    self.assertNotIn(instruction.op_str.split(",")[0], nonvolatile)

    def test_parallel_four_callers_and_real_kind(self):
        for site in self.config["parallel_writer"]["consumer_anchor_call_sites"]:
            caller = int(site, 16) + 5
            for skill_id in range(481, 487):
                for kind, value, expected in ((0, 81.0, -9.5), (1, 231.0, 115.5), (2, 81.0, 81.0)):
                    self.assertEqual(self.run_stub(skill_id, kind, value, True, caller), expected)

    def test_parallel_same_callers_active_skills_preserved(self):
        for site in self.config["parallel_writer"]["consumer_anchor_call_sites"]:
            for skill_id in (1, 480, 487, 500):
                for kind in (0, 1, 2):
                    self.assertEqual(self.run_stub(skill_id, kind, 81.0, True, int(site, 16) + 5), 81.0)

    def test_parallel_other_callers_never_read_arbitrary_r15(self):
        for caller in (0x1405A8C31, 0x1405A8C33, 0x1405A8C32 + (1 << 32), 0x145EE0123):
            for kind in (0, 1, 2):
                self.assertEqual(self.run_stub(481, kind, 81.0, True, caller, True), 81.0)


class ManifestLifecycleTests(unittest.TestCase):
    """Small synthetic PE: exercise real write/readback and drift refusal."""
    def make_fixture(self, folder):
        data = bytearray(0x800)
        data[:2] = b"MZ"
        struct.pack_into("<I", data, 0x3C, 0x80)
        data[0x80:0x84] = b"PE\0\0"
        struct.pack_into("<HH", data, 0x84, 0x8664, 1)
        struct.pack_into("<H", data, 0x94, 0xF0)
        struct.pack_into("<H", data, 0x98, 0x20B)
        struct.pack_into("<Q", data, 0xB0, 0x140000000)
        struct.pack_into("<II", data, 0xB8, 0x1000, 0x200)
        struct.pack_into("<II", data, 0xD0, 0x2000, 0x200)
        data[0x188:0x190] = b".text\0\0\0"
        struct.pack_into("<IIII", data, 0x190, 0x200, 0x1000, 0x600, 0x200)
        struct.pack_into("<I", data, 0x1AC, 0x60000020)
        data[0x220:0x224] = b"keep"
        data[0x240:0x246] = b"native"
        client = Path(folder) / "synthetic-pe.bin"
        client.write_bytes(data)
        manifest = {
            "file_size": len(data), "image_base": "0x140000000",
            "guards": [{"va": "0x140001020", "foa": 0x220, "expected_hex": b"keep".hex()}],
            "writes": [
                {"name": "vs", "va": "0x140000190", "foa": 0x190, "pe_mapping": "header",
                 "before_hex": struct.pack("<I", 0x200).hex(), "after_hex": struct.pack("<I", 0x300).hex()},
                {"name": "stub", "va": "0x140001100", "foa": 0x300,
                 "before_hex": bytes(4).hex(), "after_hex": b"leaf".hex()},
                {"name": "hook", "va": "0x140001040", "foa": 0x240,
                 "before_hex": b"native".hex(), "after_hex": b"hooked".hex()}
            ]
        }
        return client, manifest, bytes(data)

    def test_exact_range_apply_revert_with_header_mapping(self):
        with tempfile.TemporaryDirectory() as folder:
            client, manifest, before = self.make_fixture(folder)
            self.assertEqual(state(client, manifest)["state"], "before")
            self.assertEqual(mutate(client, manifest, False)["state"], "after")
            after = client.read_bytes()
            allowed = {offset for write in manifest["writes"] for offset in range(write["foa"], write["foa"] + len(bytes.fromhex(write["before_hex"])))}
            self.assertTrue(all(old == new or index in allowed for index, (old, new) in enumerate(zip(before, after))))
            self.assertEqual(len(after), len(before))
            self.assertEqual(mutate(client, manifest, True)["state"], "before")
            self.assertEqual(client.read_bytes(), before)

    def test_drift_between_initial_state_and_same_handle_check_refuses_writes(self):
        with tempfile.TemporaryDirectory() as folder:
            client, manifest, before = self.make_fixture(folder)
            original_state = patch_module.state

            def drift_after_state(path, description):
                result = original_state(path, description)
                with path.open("r+b") as stream:
                    stream.seek(0x220)
                    stream.write(b"drft")
                return result

            with mock_patch.object(patch_module, "state", side_effect=drift_after_state):
                with self.assertRaisesRegex(ValueError, "consumer changed before write"):
                    mutate(client, manifest, False)
            expected = bytearray(before)
            expected[0x220:0x224] = b"drft"
            self.assertEqual(client.read_bytes(), expected)

    def test_changed_patch_range_refuses_all_writes(self):
        with tempfile.TemporaryDirectory() as folder:
            client, manifest, before = self.make_fixture(folder)
            data = bytearray(before)
            data[0x300] = 0xCC
            client.write_bytes(data)
            with self.assertRaisesRegex(ValueError, "expected before exact ranges"):
                mutate(client, manifest, False)
            self.assertEqual(client.read_bytes(), data)

    def test_running_exact_image_refuses_write_without_affecting_other_instance(self):
        with tempfile.TemporaryDirectory() as folder:
            client, manifest, before = self.make_fixture(folder)
            own = SimpleNamespace(pid=123, info={"pid": 123, "exe": str(client.resolve())})
            other = SimpleNamespace(pid=124, info={"pid": 124, "exe": str(Path(folder) / "other" / client.name)})
            with mock_patch("psutil.process_iter", return_value=[own, other]):
                with self.assertRaisesRegex(RuntimeError, "PID 123"):
                    mutate(client, manifest, False)
            self.assertEqual(client.read_bytes(), before)
            with mock_patch("psutil.process_iter", return_value=[other]):
                self.assertEqual(mutate(client, manifest, False)["state"], "after")


if __name__ == "__main__":
    unittest.main(verbosity=2)
