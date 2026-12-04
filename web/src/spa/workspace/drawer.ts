export type Drawer = "sidebar" | "inspector" | "notebook";
export type DrawerState = Drawer | null;

export function toggleDrawer(current: DrawerState, drawer: Drawer): DrawerState {
  return current === drawer ? null : drawer;
}
