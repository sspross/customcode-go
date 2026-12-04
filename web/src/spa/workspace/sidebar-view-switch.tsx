import { Segmented, type SegmentedOption } from "@/components/ui/segmented";
import { ByMachineViewIcon, SplitViewIcon } from "@/workspace/icons";
import type { SidebarView } from "@/workspace/sidebar-view";

const SIDEBAR_VIEW_OPTIONS: readonly SegmentedOption<SidebarView>[] = [
  {
    value: "split",
    label: "Split",
    icon: <SplitViewIcon className="flex-none" />,
    title: "Projects and Machines in two lists",
    testId: "sidebar-view-split",
  },
  {
    value: "by-machine",
    label: "By Machine",
    icon: <ByMachineViewIcon className="flex-none" />,
    title: "Projects grouped under their Machine",
    testId: "sidebar-view-by-machine",
  },
];

export function SidebarViewSwitch({
  view,
  onChange,
  className,
  tabClassName,
}: {
  view: SidebarView;
  onChange: (next: SidebarView) => void;
  className?: string;
  tabClassName?: string;
}) {
  return (
    <Segmented
      options={SIDEBAR_VIEW_OPTIONS}
      value={view}
      onChange={onChange}
      label="Sidebar view"
      testId="sidebar-view-switch"
      className={className}
      tabClassName={tabClassName}
    />
  );
}
