package org.telegram.ui.Plugins;

/** Compile-time stub; the real interface lives in the RespeGram APK. */
public interface RespeGramPlugin {
    void onLoad(RespeGramPluginContext context) throws Exception;

    default void onUnload() {
    }
}
