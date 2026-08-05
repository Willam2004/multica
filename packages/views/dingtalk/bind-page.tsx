"use client";

import { useEffect, useState } from "react";
import { api } from "@multica/core/api";
import { useAuthStore } from "@multica/core/auth";
import { Button } from "@multica/ui/components/ui/button";
import { Card, CardContent } from "@multica/ui/components/ui/card";
import { useT } from "../i18n";
import { useNavigation } from "../navigation";

type RedeemState =
  | { kind: "idle" }
  | { kind: "redeeming" }
  | { kind: "done" }
  | { kind: "needs-auth" }
  | { kind: "error"; reason: string };

export function DingTalkBindPage({ token }: { token: string | null }) {
  const { t } = useT("common");
  const user = useAuthStore((state) => state.user);
  const isAuthLoading = useAuthStore((state) => state.isLoading);
  const navigation = useNavigation();
  const [state, setState] = useState<RedeemState>({ kind: "idle" });

  useEffect(() => {
    if (!token) { setState({ kind: "error", reason: "missing_token" }); return; }
    if (isAuthLoading) return;
    if (!user) { setState({ kind: "needs-auth" }); return; }
    if (state.kind !== "idle" && state.kind !== "needs-auth") return;
    setState({ kind: "redeeming" });
    void api.redeemDingTalkBindingToken(token)
      .then(() => setState({ kind: "done" }))
      .catch((error: unknown) => setState({ kind: "error", reason: redemptionFailureReason(error) }));
  }, [token, user, isAuthLoading, state.kind]);

  return (
    <div className="mx-auto flex min-h-screen max-w-md flex-col items-center justify-center p-6">
      <Card className="w-full">
        <CardContent className="space-y-4">
          <h1 className="text-title font-semibold">{t(($) => $.dingtalk_bind.page_title)}</h1>
          {state.kind === "idle" || state.kind === "redeeming" ? (
            <p className="text-body text-muted-foreground">{t(($) => $.dingtalk_bind.redeeming)}</p>
          ) : state.kind === "needs-auth" ? (
            <>
              <p className="text-body text-muted-foreground">{t(($) => $.dingtalk_bind.needs_auth_description)}</p>
              <Button size="sm" onClick={() => navigation.push(`/login?next=${encodeURIComponent(`/dingtalk/bind?token=${encodeURIComponent(token ?? "")}`)}`)}>
                {t(($) => $.dingtalk_bind.sign_in)}
              </Button>
            </>
          ) : state.kind === "done" ? (
            <>
              <p className="text-body font-medium">{t(($) => $.dingtalk_bind.done_title)}</p>
              <p className="text-caption text-muted-foreground">{t(($) => $.dingtalk_bind.done_description)}</p>
            </>
          ) : (
            <>
              <p className="text-body font-medium">{t(($) => $.dingtalk_bind.error_title)}</p>
              <p className="text-caption text-muted-foreground">
                {(() => {
                  switch (state.reason) {
                    case "missing_token":
                      return t(($) => $.dingtalk_bind.error_missing_token);
                    case "expired":
                      return t(($) => $.dingtalk_bind.error_expired);
                    case "already_bound":
                      return t(($) => $.dingtalk_bind.error_already_bound);
                    case "not_member":
                      return t(($) => $.dingtalk_bind.error_not_member);
                    default:
                      return t(($) => $.dingtalk_bind.error_unknown);
                  }
                })()}
              </p>
              <p className="text-micro text-muted-foreground">{t(($) => $.dingtalk_bind.error_admin_hint)}</p>
            </>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function redemptionFailureReason(error: unknown): string {
  const message = error instanceof Error ? error.message.toLowerCase() : "";
  if (message.includes("invalid") || message.includes("expired") || message.includes("410")) return "expired";
  if (message.includes("already bound") || message.includes("409")) return "already_bound";
  if (message.includes("workspace member") || message.includes("403")) return "not_member";
  return "unknown";
}
