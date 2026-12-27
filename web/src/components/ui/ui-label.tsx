"use client";

import { useTranslations } from "next-intl";

type Label = "close" | "more" | "morePages" | "previousSlide" | "nextSlide" | "sidebar" | "mobileSidebar" | "toggleSidebar";

export function UiLabel({ name }: { name: Label }) {
  const t = useTranslations("uiCommon");
  return t(name);
}
