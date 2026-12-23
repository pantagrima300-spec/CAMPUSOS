import * as SecureStore from "expo-secure-store";

/**
 * The refresh token is the only long-lived credential on the device. It lives
 * in the OS keystore (iOS Keychain / Android Keystore) via expo-secure-store,
 * never in AsyncStorage or app files, and is not synced or backed up.
 */
const KEY = "campusos.refresh_token";
const OPTIONS: SecureStore.SecureStoreOptions = { keychainAccessible: SecureStore.AFTER_FIRST_UNLOCK_THIS_DEVICE_ONLY };

export const tokenStore = {
  get: (): Promise<string | null> => SecureStore.getItemAsync(KEY, OPTIONS),
  set: (value: string): Promise<void> => SecureStore.setItemAsync(KEY, value, OPTIONS),
  clear: (): Promise<void> => SecureStore.deleteItemAsync(KEY, OPTIONS),
};
