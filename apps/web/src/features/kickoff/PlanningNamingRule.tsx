import { Tag } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@keel/ui/components/sheet";

const types = [
  ["srv", "服务器", "Server"],
  ["sw / rtr", "交换机 / 路由器", "Switch / router"],
  ["sto / ctl", "存储一体机 / 控制器", "Storage appliance / controller"],
  [
    "rks / ctr / str",
    "整柜系统 / 计算托盘 / 交换托盘",
    "Rack-scale system / compute tray / switch tray",
  ],
  ["psh / pdu / ups", "电源架 / PDU / UPS", "Power shelf / PDU / UPS"],
  [
    "pan / cdu",
    "配线架 / 冷却液分配单元",
    "Patch panel / coolant distribution unit",
  ],
  [
    "acc / nic / hca / dpu",
    "独立追踪的 GPU、网卡、HCA 或 DPU",
    "Independently tracked GPU, NIC, HCA or DPU",
  ],
] as const;

const roles = [
  [
    "gpu / cpu / mgt / fm",
    "GPU 计算 / CPU 计算 / 带内管理 / Fabric 管理",
    "GPU compute / CPU compute / in-band management / fabric management",
  ],
  [
    "glf / gsp / gss",
    "GPU Leaf / Spine / Super Spine",
    "GPU leaf / spine / super spine",
  ],
  ["clf / csp", "CPU Leaf / Spine", "CPU leaf / spine"],
  [
    "sto / sfe / sbe",
    "存储服务 / 存储前端 / 存储后端",
    "Storage service / storage front end / storage back end",
  ],
  [
    "oob / oag / bdr",
    "带外接入 / 带外汇聚 / 边界接入",
    "Out-of-band access / aggregation / border",
  ],
  [
    "nvl / cmp",
    "NVLink 互联 / 计算网接入",
    "NVLink interconnect / compute network access",
  ],
  [
    "pwr / ptc / clg",
    "供配电 / 无源配线 / 冷却",
    "Power / passive patching / cooling",
  ],
] as const;

export function PlanningNamingRule({
  w,
}: {
  w: (zh: string, en: string) => string;
}) {
  return (
    <Sheet>
      <SheetTrigger asChild>
        <Button variant="outline" size="sm">
          <Tag className="size-4" />
          {w("设备命名规范", "Device naming")}
        </Button>
      </SheetTrigger>
      <SheetContent className="overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>{w("设备命名规范", "Device naming")}</SheetTitle>
          <SheetDescription>
            {w(
              "交互式开局生成规划名称，Fabric 和 Provision 按同一 CI 继承。",
              "Engineering Kickoff generates planned names. Fabric and Provision inherit them on the same CI.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 px-4 pb-5">
          <div className="space-y-2 rounded-lg border bg-muted/30 p-4">
            <p className="text-sm font-medium">
              {w(
                "项目缩写－机房－机柜－位置－类型－角色－数字 ID",
                "Project-room-rack-position-type-role-numeric ID",
              )}
            </p>
            <code className="block break-all font-mono text-sm">
              kf1-dc1-a03-u21-srv-gpu-00001
            </code>
            <p className="text-xs text-muted-foreground">
              {w(
                "示例为 A03 柜 U21 起装的 GPU 服务器。",
                "Example: GPU server starting at U21 in rack A03.",
              )}
            </p>
          </div>
          <p className="text-sm text-muted-foreground">
            {w(
              "项目使用项目短代码。u05 为起始 U 位，u05h 为 5.5U，all 为整柜，s03 为已登记的第 3 槽，unk 表示待确认。数字 ID 的起始宽度为五位，同一设备移位后仍沿用原编号。",
              "The project supplies its short code. u05 is the start U, u05h is 5.5U, all means a full rack, s03 means recorded slot 3, and unk is unconfirmed. Numeric IDs start at five digits and stay with the device when it moves.",
            )}
          </p>
          {(
            [
              [w("设备类型", "Device types"), types],
              [w("设备角色", "Device roles"), roles],
            ] as const
          ).map(([title, rows]) => (
            <section key={title}>
              <h3 className="mb-2 text-sm font-semibold">{title}</h3>
              <dl className="divide-y border-y">
                {rows.map(([code, zh, en]) => (
                  <div
                    key={code}
                    className="grid grid-cols-[9rem_1fr] gap-2 py-2 text-sm"
                  >
                    <dt className="font-mono">{code}</dt>
                    <dd className="text-muted-foreground">{w(zh, en)}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
      </SheetContent>
    </Sheet>
  );
}
