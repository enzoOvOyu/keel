import { csrfHeaders } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";

export const recognitionHeaders = (key?: string) => ({
  ...csrfHeaders(),
  "Idempotency-Key": key || crypto.randomUUID(),
});

export function useRecognitionWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
