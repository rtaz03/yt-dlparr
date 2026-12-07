import type { MessageCode, UserMessage } from "@/api/gen/api.schemas.ts";
import { codeId } from "./code-id.ts";
import { i18n } from "./i18n.ts";

export type Params = UserMessage["params"];

export type MessageLike = {
  code: string;
  params?: Params;
  detail: string;
};

export function messageFor(m: MessageLike): string {
  const id = codeId(m.code);
  return id in i18n.messages ? i18n._(id, m.params) : m.detail;
}

export function codeMessage(code: MessageCode, params: Params = {}): string {
  return i18n._(codeId(code), params);
}
