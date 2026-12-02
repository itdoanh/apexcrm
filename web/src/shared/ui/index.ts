/**
 * Barrel export cua bo thanh phan UI dung chung.
 *
 * Quy tac FSD (docs/07 §1.2): `shared` KHONG import tu `entities`/`features`.
 * File nay chi export phan dung chung, khong phu thuoc gi.
 */

export { Badge } from "./Badge";
export type { BadgeProps, BadgeTone } from "./Badge";

export { Button } from "./Button";
export type {
  ButtonProps,
  ButtonSize,
  ButtonVariant,
} from "./Button";

export { Card, CardHeader, Inset } from "./Card";
export type { CardHeaderProps, CardProps } from "./Card";

export { EmptyState, NoResultsState } from "./EmptyState";
export type { EmptyStateProps } from "./EmptyState";

export { Icon } from "./Icon";
export type { IconName, IconProps } from "./Icon";

export { Input } from "./Input";
export type { InputProps, InputSize } from "./Input";

export { Sheet } from "./Sheet";
export type { SheetProps } from "./Sheet";

export {
  SkeletonBlock,
  SkeletonLine,
  SkeletonRegion,
  SkeletonStat,
  SkeletonTable,
} from "./Skeleton";

export { Tabs } from "./Tabs";
export type { TabItem, TabsProps } from "./Tabs";

export { ToastViewport } from "./ToastViewport";
export { toast } from "./toast-store";
export type { Toast, ToastAction, ToastTone } from "./toast-store";
