package com.respegram.plugin;

import org.telegram.ui.Plugins.RespeGramPlugin;
import org.telegram.ui.Plugins.RespeGramPluginContext;

/** Minimal plugin: proves loading works and shows the available API. */
public class HelloPlugin implements RespeGramPlugin {

    private RespeGramPluginContext context;

    @Override
    public void onLoad(RespeGramPluginContext context) {
        this.context = context;
        final int starts = context.getPrefs().getInt("starts", 0) + 1;
        context.getPrefs().edit().putInt("starts", starts).apply();
        context.log("hello from the example plugin, start #" + starts);
    }

    @Override
    public void onUnload() {
        if (context != null) {
            context.log("bye");
        }
    }
}
