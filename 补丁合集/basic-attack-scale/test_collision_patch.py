"""Only the new true-copy collision leaf, with bounded exact stack gates."""
import struct
import unittest
from pathlib import Path

import unicorn as uc
from unicorn.x86_const import *
from capstone import Cs, CS_ARCH_X86, CS_MODE_64

from collision_patch import build_stub
from patch import load_json


class CollisionLeafTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.config = load_json(Path(__file__).with_name("collision.json"))
        cls.route = cls.config["routes"][0]
        cls.code = build_stub(cls.config, cls.route)

    def run_leaf(self, bonus, returns, compare_value=4, invalid_actor=False):
        cave = int(self.route["cave_va"], 16)
        machine = uc.Uc(uc.UC_ARCH_X86, uc.UC_MODE_64)
        machine.mem_map(cave & ~0xFFF, 0x1000)
        machine.mem_write(cave, self.code)
        machine.mem_map(0x100000, 0x4000)
        machine.mem_map(0x200000, 0x2000)
        actor, descriptor, rsp, stop = 0x101000, 0x102000, 0x200008, 0x201000
        initial = bytearray(bytes(index % 251 for index in range(0x1000)))
        key = int(self.config["xor_key"], 16)
        encoded = ((bonus + 4) ^ key) & 0xFFFFFFFF
        at = self.config["actor_bonus_offset"]
        struct.pack_into("<II", initial, at, encoded, (encoded + bonus + 196) & 0xFFFFFFFF)
        machine.mem_write(actor, bytes(initial))
        machine.mem_write(descriptor + 0x270, struct.pack("<I", compare_value))
        machine.mem_write(rsp, struct.pack("<Q", stop))
        for offset, address in returns.items():
            machine.mem_write(rsp + offset, struct.pack("<Q", address))
        nonvolatile = (UC_X86_REG_RBX, UC_X86_REG_RBP, UC_X86_REG_RSI, UC_X86_REG_RDI,
                       UC_X86_REG_R12, UC_X86_REG_R13, UC_X86_REG_R14, UC_X86_REG_R15,
                       UC_X86_REG_XMM6, UC_X86_REG_XMM7, UC_X86_REG_XMM8, UC_X86_REG_XMM9,
                       UC_X86_REG_XMM10, UC_X86_REG_XMM11, UC_X86_REG_XMM12,
                       UC_X86_REG_XMM13, UC_X86_REG_XMM14, UC_X86_REG_XMM15)
        for index, register in enumerate(nonvolatile):
            machine.reg_write(register, 0x12345000 + index)
        machine.reg_write(UC_X86_REG_RSP, rsp)
        machine.reg_write(UC_X86_REG_RDI, 0xDEAD000000 if invalid_actor else actor)
        machine.reg_write(UC_X86_REG_RSI, descriptor)
        before_regs = {register: machine.reg_read(register) for register in nonvolatile}
        machine.emu_start(cave, stop, count=150)
        self.assertEqual(machine.reg_read(UC_X86_REG_RIP), stop)
        self.assertEqual(machine.reg_read(UC_X86_REG_RSP), rsp + 8)
        self.assertEqual({register: machine.reg_read(register) for register in nonvolatile}, before_regs)
        flags = machine.reg_read(UC_X86_REG_EFLAGS)
        self.assertEqual(bool(flags & 0x40), compare_value == 4)
        self.assertEqual(bool(flags & 1), compare_value < 4)
        result = bytes(machine.mem_read(actor, len(initial)))
        stored, guard = struct.unpack_from("<II", result, at)
        decoded = ((stored ^ key) - 4) & 0xFFFFFFFF
        if decoded & 0x80000000:
            decoded -= 1 << 32
        self.assertEqual(guard, (stored + decoded + 196) & 0xFFFFFFFF)
        # Raw attack, weapon flag, absolute fields and all other actor bytes
        # remain byte-identical; only the protected bonus pair can change.
        self.assertEqual(result[:at], initial[:at])
        self.assertEqual(result[at + 8:], initial[at + 8:])
        return decoded

    def test_direct_main_coefficient_encoding_guard_and_original_cmp_flags(self):
        main = int(self.config["main_consumer_return_va"], 16)
        for bonus in (-100, -99, -50, -1, 0, 1, 81, 100, 181, 10000):
            for compare_value in (0, 4, 5):
                with self.subTest(bonus=bonus, cmp=compare_value):
                    self.assertEqual(self.run_leaf(bonus, {0x60: main}, compare_value), int((bonus + 100) * 0.5 - 100))

    def test_each_known_wrapper_uses_its_exact_frame_stride(self):
        main = int(self.config["main_consumer_return_va"], 16)
        for wrapper in self.config["wrapper_returns"]:
            returns = {0x60: int(wrapper["return_va"], 16), wrapper["consumer_stack_offset"]: main}
            self.assertEqual(self.run_leaf(81, returns), -9)
            returns[wrapper["consumer_stack_offset"]] = main + 1
            self.assertEqual(self.run_leaf(81, returns, invalid_actor=True), 81)
        special = next(wrapper for wrapper in self.config["wrapper_returns"] if wrapper["consumer_stack_offset"] == 0xA0)
        self.assertEqual(self.run_leaf(81, {0x60: int(special["return_va"], 16), 0x90: main, 0xA0: main + 1}, invalid_actor=True), 81)

    def test_component_active_and_nearby_consumers_never_touch_actor(self):
        for source in (0x14538D6EF, 0x140AC70E0, 0x145D3BDB7, 0x145D3BDB9, 0x145D3BDB8 + (1 << 32)):
            self.assertEqual(self.run_leaf(81, {0x60: source, 0x90: 0x145D3BDB8}, invalid_actor=True), 81)

    def test_leaf_instruction_and_slot_contract(self):
        self.assertLessEqual(len(self.code), self.route["cave_capacity"])
        replay = bytes.fromhex(self.route["hook_expected_hex"])
        self.assertIn(replay + b"\xc3", self.code)
        nonvolatile = {"rsp", "rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"}
        nonvolatile.update(f"xmm{index}" for index in range(6, 16))
        for instruction in Cs(CS_ARCH_X86, CS_MODE_64).disasm(self.code[:-8], int(self.route["cave_va"], 16)):
            self.assertNotIn(instruction.mnemonic, {"call", "push", "pop", "enter", "leave"})
            if instruction.mnemonic not in {"ret", "cmp"}:
                self.assertNotIn(instruction.op_str.split(",")[0], nonvolatile)

    def test_native_nullable_dispatch_returns_without_true_copy_hook(self):
        contract = next(guard for guard in self.config["native_contract_guards"] if guard["va"] == "0x14578FC10")
        dispatch = int(contract["va"], 16)
        machine = uc.Uc(uc.UC_ARCH_X86, uc.UC_MODE_64)
        machine.mem_map(dispatch & ~0xFFF, 0x1000)
        machine.mem_write(dispatch, bytes.fromhex(contract["expected_hex"]))
        machine.mem_map(0x200000, 0x2000)
        rsp, stop = 0x200008, 0x201000
        machine.mem_write(rsp, struct.pack("<Q", stop))
        machine.reg_write(UC_X86_REG_RSP, rsp)
        machine.reg_write(UC_X86_REG_RDX, 0)
        machine.reg_write(UC_X86_REG_RCX, 0xDEAD000000)
        machine.emu_start(dispatch, stop, count=5)
        self.assertEqual(machine.reg_read(UC_X86_REG_RIP), stop)
        self.assertEqual(machine.reg_read(UC_X86_REG_RSP), rsp + 8)


if __name__ == "__main__":
    unittest.main(verbosity=2)
