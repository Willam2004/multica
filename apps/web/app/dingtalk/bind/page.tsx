"use client";

import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { DingTalkBindPage } from "@multica/views/dingtalk";

function DingTalkBindPageContent() {
  const searchParams = useSearchParams();
  return <DingTalkBindPage token={searchParams.get("token")} />;
}

export default function Page() {
  return <Suspense fallback={null}><DingTalkBindPageContent /></Suspense>;
}
