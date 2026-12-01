# 吉秀固定红色阶段

正式身份56156，普通、任务、魂青龙大会共用`monster/newmonsters/shonan/kinshou/kinshou.mob`。2026-11-02用户确认原本阶段切换正常，真正问题是玩家施加的DEBUFF也会触发蓝色受击回血；最终要求移除阶段转换，固定红色阶段。该最终决定覆盖红15秒／蓝2秒、回血1/100及回血0的中间方案，也撤回上一轮独立PROC计时。

本项正式制作源直接维护在根`script/`的两份原生数据中：

- `monster/newmonsters/shonan/kinshou/action/proc.act`
- `monster/newmonsters/shonan/kinshou/animation/proc.ani`

ACT只保留一个LIMIT 1初始化触发器，DO BEHAVIOR ME 0执行原红色行为：SET ATTACK ACTION=1、SET WHOLE DAMAGETYPE=0、红色轮廓255／5／5／2，以及ATTACK 0的触发器0开启。红色原行为去掉CASTING后逐字保留。蓝色／过渡行为、所有CASTING／NEXT BEHAVIOR、ON DAMAGE回血触发器、RESTORE和上一轮FRAME阶段派发均删除；不另造定时器或回血通道。

ANI恢复原LOOP=1、六帧各150ms的不可见PROC动画，只承接原动作更新，不再拥有阶段时间轴。MOB、AI、其它攻击动作、BOSS数值、普通大会血条DLL与武器调整保持当前内容；普通／任务／魂共用该身份同步生效。

恢复或重新设计蓝／红机制需沿用户新指令处理，不重放本记录的旧循环方案。原生读条与LIMIT的静态事实仍有效，用户后续确认已否定“阶段未推进”的推断，不能再以此恢复独立计时或宣称原生回调故障。

修改这两份脚本后，用明确两行路径清单调用现役`Pvf110.Cli.dll sync-script <script目录> --paths <清单>`，再用`batch-json-records`回读。本轮修改2／新增0／触达0／缺失0、21.232秒，现役两条回读通过，sk.dat未变。游戏数据无需构建服务端或DLL，AI不启动客户端／服务端。精确前值、收据、当前部署与用户实机项见[持续记录](../../../../知识区/维护记录/黄龙大会与翻新武器收益_20261102/吉秀阶段循环修复.md)。
