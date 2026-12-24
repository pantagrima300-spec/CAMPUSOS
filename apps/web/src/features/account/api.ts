import { accountDeletedSchema } from "@campusos/api-contracts";
import { authedDownload, authedHttp } from "../../lib/session";

export const exportData = () => authedDownload("/me/export");
export const deleteAccount = (password: string) => authedHttp("/me", accountDeletedSchema, { method: "DELETE", body: { password } });
