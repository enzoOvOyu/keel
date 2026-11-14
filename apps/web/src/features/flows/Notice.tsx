import { APIError } from "@keel/api-client/index";
import { ErrorNotice } from "../admin/common";
export function FlowErrorNotice({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  const visible =
    error instanceof Error && !(error instanceof APIError)
      ? new APIError("FLOW_OPERATION_FAILED", error.message)
      : error;
  return <ErrorNotice error={visible} retry={retry} />;
}
