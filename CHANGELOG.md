# Changelog 🚀

All notable changes to the **GoFilament** framework will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [Unreleased]

### Added
- **`leads.Screens.Pipeline`**: a dashboard widget with how many leads are at each stage, which opens them.
- **`ChartWidget.CurrencyUsing`** chooses a chart's currency for each request, for panels whose users have different ones.
- **`training.Config.More`**: lessons that are only known when someone looks, such as the ones a shop writes itself. They come after the fixed ones, are for reading, and count with them.
- **`leads.MessagesConfig.CanSee`** decides who writes to many leads, besides who changes leads.
- **`planner.Leads`** lets people finish and move the leads on their day plan (`Config.Others[planner.LeadKey]`), and **`campaigns.Tally`** counts the leads and customers of campaigns from golaravel's `pkg/leads`. Both were in gofilament-affiliates, for its partners only.
- **A setup checklist step that is done on another page: `SetupStep.Link`**, such as reading and signing an agreement. The Flutter admin shows a button, and looks at the step again when the user comes back.
- **`signing.SignFields` and `signing.Signed`** (`pkg/signing`): the fields of a countersignature in an action's form, and the signature they give.
- **An account's own email: `pkg/mailboxes`**, the screen for golaravel's new `pkg/mailboxes`. Accounts type the settings of their mailbox (Gmail, Microsoft 365, Zoho or any server), send a test email, and their emails go out from there. A dashboard notice tells them when it stops working. See `DOCUMENTATION.md`, section 41.
- **Quotation requests with approval stages: `pkg/quotes`**, the screens for golaravel's new `pkg/quotes` and `pkg/approval`. Staff write and send quotations that customers asked for, people with the right role approve or send them back, and the boss chooses the stages. See `DOCUMENTATION.md`, section 40.

### Fixed
- **A badge or text was empty when the record also has a private field of the same name**, such as `status` next to `Status`. The public field is now used.
- **Hidden fields in the rows of a repeater were shown in the Flutter admin**, as a text box anyone could change. They are kept with the row and not shown.

## [v1.101.0] - 2026-12-31

### Added
- **Contracts, stages and licences: `pkg/contracts`**, the screens for golaravel's new `pkg/contracts`. Support plans and hosting that are invoiced every few months, projects paid in stages, included hours, and licences, domain names and certificates with their renewals. Two dashboard widgets show the income a month and what ends soon. See `DOCUMENTATION.md`, section 39.
- **`TextEntry(...).MoneyIn(func(record) string)`** in infolists shows a number as money in the record's own currency, such as `LKR 25,000.00`, and **`Section(...).HiddenWhen(func(record) bool)`** leaves a section out of the records that have nothing for it.
- **A signature field: `forms.Signature(name)`.** A box to sign in with a finger, a pen or the mouse, in the forms of resources and actions. The server checks the drawing, and `forms.SignatureInk` gives it as a small PNG. Built into the Flutter admin (`InkPad` for screens of your own); the web panel shows a signature but doesn't take one.
- **Documents that people sign: `pkg/signing`.** `RuleField` lets staff choose how a document may be signed, and `Editor` puts "Change with AI" and "Copy a prompt for your own AI" under a document's text. The page to read, print and sign is golaravel's `pkg/signing`. See `docs/signing.md`.
- `infolists.TextEntry(…).Formatted()` shows the headings, lists and bold words of a Markdown text instead of its # and stars, on the web and in the Flutter admin.
- **Paper sizes in the print studio and for receipts made in the app.** The print studio asks an option only when another one has a value (golaravel's `printdesign.Option.When`), such as the width and height of a paper size of one's own, and takes numbers of a long range as typed text. `PrintPaper` is golaravel's `printing.Paper` in Dart, and `PrintRoll(paper: …)` prints a receipt on a sheet, for a till with an inkjet or laser printer.

- **The account area of the web panel is that of the Flutter admin.** The avatar opens the account menu: who is signed in, with their role, cards for *Your account*, *Settings*, *AI apps*, *Roles* and the tenant's settings, the items of `Panel.UserMenu`, the workspace, light, dark or as the device has it, the language, and *Sign out*, which asks first. On phones it fills the screen. `examples/account` is a panel to look at it.
- **Settings on the web**, at `<panel>/profile/settings`: appearance, language and sidebar, as in the Flutter admin.

### Changed
- **Your account and AI apps open inside the panel**, beside its menu and top bar, and in a browser tab, instead of on a page of their own. Changing the password, two-factor sign-in and recovery codes stay there too, also when something typed was wrong.
- Without a choice of light or dark a web panel now follows the device when it changes. It used to keep what the device had on the first visit.
- `UserMenu` items for `/profile` and `/logout` are left out, as the menu has them. The menu is a `<dialog>` now, so styles for `.filament-user-menu > summary` no longer apply.
- A brand with only light or only dark (`Brand.ThemeMode`) has no light and dark button in the web top bar, as in the Flutter admin.

### Fixed
- Two-factor sign-in can be turned off on the web in an app that keeps no passwords: the page now asks for a code.

## [v1.100.0] - 2026-12-31

### Added
- **Split view for the browser tabs.** In a panel with `BrowserTabs()`, two tabs can be shown side by side on computers and tablets, on the web and in the Flutter admin: with the split button after the tabs, by a right-click on a tab, or by dragging a tab onto the page. The line between them is dragged or moved with the arrow keys, a screen chosen in the menu opens in the side being worked in, a save on one side refreshes the other, and the pair is remembered. `filament.BrowserTabs{NoSplit: true}` leaves it out. See `DOCUMENTATION.md`, section 4, "Split view".

### Changed
- Web pages of a panel follow at once when dark mode is switched in another window of the same browser.

## [v1.99.0] - 2026-12-31

### Added
- **Record pages beside the menu: `Panel.PagesInLayout()`.** On desktops the Flutter admin opens a record's page in the content area, with the sidebar and the top bar still there, instead of over the whole window. The address names the record. Tablets and phones keep the whole screen for it. Off unless a panel turns it on; `BrowserTabs` includes it. See `DOCUMENTATION.md`, section 4, "Pages beside the menu".
- **Signing in with something other than an email address: `LoginPage.IdentifierLabel`.** `filament.LoginPage{IdentifierLabel: "Student number"}` renames the field on the web sign-in page and lets it take any text. A `RememberLabel` of `"-"` leaves the "Remember me" box out.
- **Choices above the dashboard: `Panel.DashboardFilters`.** Such as which company, or real and test figures. Every widget reads them with `filament.DashboardChoice(ctx, name)`, and choosing another one loads the dashboard again, on the web and in the Flutter admin. A choice with a single option is not shown. See `DOCUMENTATION.md`, "Choices above the dashboard".
- **Dashboard tables and breakdowns.** `TableWidgetColumn.Wrap` shows long texts on several lines, `TableWidgetColumn.Colors` colours a column's values, such as states, `Share` sets a column's width, `HideOnPhone` leaves it out on phones, and `BreakdownItem.URL` opens a list from an item. Charts, tables and breakdowns can write their description for each request with `DescriptionUsing`.
- **"Group by" in the tables of a record's page.** The table of a relation manager takes `Groups` and `DefaultGroup`, as a list does. Each table on the page keeps its own group, and what was typed in the record's form stays. `OnList` is asked to sort by the group's column. Web panel only. See `DOCUMENTATION.md`, section 8.
- **The Roles page is a list like the others** on the web: it can be searched, sorted, paged and grouped (by access or number of users), and its columns can be chosen.

### Changed
- **Browser tabs and the top bar are one line** on desktops and tablets, on the web and in the Flutter admin: the menu button, the tabs, then the bar's other buttons. The page's title is gone there, as the open tab has it. Phones and panels without `BrowserTabs` look as before. A `TopbarColor` colours the line, and the open tab has the page's colours.

### Fixed
- **Browser tabs in the Flutter admin.** On phones the top bar went away while a menu or a sheet of a list was open. A list showed old rows when a record that was changed was closed with the menu.
- **Charts in the Flutter admin kept their first figures** when the dashboard was loaded again. Labels along a chart now stand under their own bar, and the last one is no longer cut off.
- **Arrows of a rise pointed down in right-to-left languages** on stat cards.
- **The support resource's list ignored its sorting and pages.** Pressing a heading did nothing, and every page showed all conversations. It now sorts by what a column shows, so `Groups` works on it too, for example from `support.WithExtension`.
- **A column that `RequiresFeature` left out could still be chosen under "Group by".**

## [v1.98.0] - 2026-12-29

### Added
- **Browser-style tabs: `Panel.BrowserTabs()`.** The pages people open stay open in tabs, on the web and in the Flutter admin: a row of tabs on desktops and tablets, and a button with the number of tabs that opens them as cards on phones. Tabs keep what was typed and where the page was, can be pinned, dragged, duplicated and reopened, and are there again the next time. Off unless a panel turns it on. See `DOCUMENTATION.md`, section 4, "Browser tabs".

## [v1.97.0] - 2026-12-29

### Added
- **Looks and own pages in `pkg/campaigns`.** *My page* can have looks to choose from pictures (`Config.Themes`), parts to switch on and order, photos, points and questions of the owner's own, a language, and a place at the front of its own domain (`Config.Front`). With `Config.Own` there is a new screen, *Pages from my AI*: copy a prompt, paste the page back, see what has to change, look at it on a phone and a computer, publish it, and go back with one press. `campaigns.Review` is the staff's list of these pages, to take one down. See `DOCUMENTATION.md`, section 31.
- **Links in presenter notes (`pkg/presentations`)** open with a click and have a Copy link button. It copies the full address, also of a page written as `/app/students`.
- **Buttons under form fields can be locked: `forms.FieldAction.Lock`.** The button is grey, says why when pointed at, and pressing it explains and can offer something to do, such as asking for access. "Make with AI" in the brand studio has one: `brandstudio.Items.PictureLock`.
- **Access requests: `pkg/access`.** The screen for golaravel's `pkg/access`, where staff allow a feature customer by customer, refuse it or take it back. See `DOCUMENTATION.md`, section 26.
- **Chats with visitors of public pages: `support.NewWebsiteChats`.** The screen for golaravel's new AI chat on landing pages and online stores: who wants to be contacted, every conversation of your own website, and a reply that takes over from the assistant. `support.DeleteOldWebsiteChats` deletes old ones. See `DOCUMENTATION.md`, section 38.

### Fixed
- **Group by on the web goes by what the column shows**, as in the Flutter admin. A column with `Value` or `ValueUsing` put its rows under "(none)" or a raw value, and a pointer field gave each row a group of its own. Headings now also say a badge's or select's label, Yes or No, and a date as the column writes it, and the column's name in a heading is in the reader's language.

## [v1.96.0] - 2026-12-27

### Security
- **The deprecated `<panel>/api/support/*` routes were open.** Visitors who were not signed in could write to support, and use the app's AI, on every panel; and unless the panel had `SupportStaff`, every one of its users could list, read and answer everyone's conversations, those of the help chat at `<panel>/api/help` included.
  - They now need a signed-in user whom the panel lets in, and everyone reaches only their own tickets.
  - **To keep a staff view on these routes, set `Panel.SupportStaff`.** It used to be everyone who passed `CanAccess`.
  - New tickets carry the help chat's user key (`<panel ID>:<user>`), so the same identifier in two panels is two people. Tickets opened through these routes before are reachable by staff only.
  - Apps on an older version can answer 404 for `<panel>/api/support/`; the help chat doesn't use it.

### Added
- **The web engine's pages are in the reader's language**, as the API's answers are: lists, forms, record pages, sign-in, the dashboard and an app's own pages in the panel, with the words of `Panel.Words` and `RegisterWords`. Resources stay as they are. What is in records stays as it was typed, apart from the columns that are wording (`status`, and those of `Panel.WordKeys`). The browser script's messages and the questions before deleting are translated too, and about 250 Arabic words of the web pages were added. German, Spanish and French panels get the buttons the Flutter app has words for. `translate="no"` on an element, or on `<html>`, leaves it alone.
- `forms.Hint(field, "…")` puts a hint under a select, a date or a radio and keeps the field's type.
- **Customers buy AI credits in the panel: `aicredits.Config.Buy`.** A screen with the packs for sale, paid with any payment gateway of the app through golaravel's new `pkg/ai/credits/packs`. Apps no longer need gofilament-saas to sell credits. See `DOCUMENTATION.md`, section 21.
- **A modern help chat, on the web and in the Flutter admin.** It shows what the assistant is doing and writes the answer out as it comes, with a stop button, questions to press, earlier chats and a bigger window, in the panel's colours, font and dark mode (golaravel's new support chat). `Panel.HelpChat` sets its title, greeting and suggested questions. The support screen shows an answer's lists and bold words instead of stars (`infolists.TimelineItem.Formatted`). See `DOCUMENTATION.md`, "Help chat and walkthroughs in the Flutter admin". An app's server must allow answers that take a minute or more.
- **Devices: `pkg/devices`**, the screens for golaravel's new `pkg/devices`. The printers, scanners and tills a small business sells or lends: what is in stock, which customer has which, repairs, and until when each warranty runs, with the ones that end soon on the dashboard. See `DOCUMENTATION.md`, section 37.
- **A list of leads from Excel in `pkg/leads`.** *Import* takes a list as people have it: headings such as "Shop name", "Mobile no" and "Remarks" are matched by themselves, names of employees and stages are understood, and whoever is on the owner's list or twice in the file is left out.
- **Imports for people's own files: `Resource.ImportHeadings`, `OnImport` and `ImportHelp`.** Other headings for a field, a check of each row that also shows in the preview, and a text before the file is chosen with a button for an empty Excel file (`GET /api/resources/:slug/import/example`). A select takes the labels people see, and long numbers from Excel keep all their digits. Problems name the field as the form does.
- **Taxes and files for the accountant: `pkg/taxes`**, the screens for golaravel's new `pkg/taxes`. VAT for each month or quarter, tax kept back from people the business paid and tax its customers kept back, with the lists behind them and payments; and one spreadsheet for the accountant for each tax year and month. *Paid* on a cost and *They paid* on an invoice ask for the tax that was kept back. See `DOCUMENTATION.md`, section 36.
- **Salary lists and gratuity in `pkg/payroll`**: spreadsheets of who is in each month's contributions and tax, half-yearly and yearly lists to hand in, and what everyone gets when they leave.
- **`xlsx.Workbook` and `xlsx.Serve`**: spreadsheets of several sheets. Columns are as wide as what is in them, and phone and identity card numbers keep all their digits.
- **Day plan and leave: `pkg/planner`**, the screens for golaravel's new `pkg/planner`. Everyone's tasks, visits and calls with what other screens want done (such as leads to get back to), as a list and as a board with the next seven days; the signed-in user's day on the dashboard; asking for leave, saying yes or no, and the days that are left. See `DOCUMENTATION.md`, section 35.
- **Boards whose columns change: `KanbanConfig.ColumnsUsing` and `Move`.** Columns can be made on every request, such as the next seven days, and moving a card can do something else than an edit.
- **`payroll.Config.CountsLeave`** says on the payslip that approved unpaid leave is off already.
- **Conversations one user may not see: `support.InboxConfig.Sees`.** An inbox shared by a team can leave out some of its conversations for some of its users, such as someone else's customers.
- **Panels in Arabic.** Every screen, message and setting of gofilament has Arabic words, and the Flutter admin lays itself
  out from right to left with an Arabic font (Tajawal, included). `Panel.Locales("en", "ar")` switches it on; people pick the
  language on their account, or get their browser's.
- **Your own words**: `Panel.Words(fsys, dir)`, or `filament.RegisterWords` for a plugin, adds `<locale>.json` files with the
  English text as the key. The panel's API answers in the language of the request; records are left alone. `WordKeys` names
  more fields with wording, `Context.Word` translates a text, and `RegisterAppWords` is for `tr('…')` in a Flutter app.
- `Panel.OnLocale` runs when a signed-in person picks a language, to keep it with them.
- `PrintRoll` prints from right to left (`rtl`).
- **Formulas in reports: `reports.Formula` and `reports.Working`.** A figure in a report table opens how it was worked out when it is clicked, in words and with the amounts, and the cells and tiles it was worked out from take the colours of the formula's terms while it is open. See `DOCUMENTATION.md`, "Report popovers".
- **Goals and commission: `pkg/goals`**, the screens for golaravel's new `pkg/goals`. A goal for each month, how far everyone is, and the commission and bonus they earn; employees see their own, also on the dashboard. See `DOCUMENTATION.md`, section 34.
- **Costs and suppliers: `pkg/costs`**, the screens for golaravel's new `pkg/costs`. What a small business paid, bills to pay with their day, a photo of the receipt, costs that come back every month, suppliers with what is owed to them, and what employees paid themselves and want back. See `DOCUMENTATION.md`, section 33.
- **Quotes and invoices: `pkg/sales`**, the screens for golaravel's new `pkg/sales`. Quotes the customer answers on a page of their own, invoices with payments and credit notes, invoices that come back every month or year, a price list, sending by WhatsApp or email, and who still has to pay on the dashboard. See `DOCUMENTATION.md`, section 32.
- **Campaigns: `pkg/campaigns`**, a link and QR code for each post, ad or leaflet, how often it was opened, and how many leads and customers it brought, with a screen for the owner's own page (golaravel's new `pkg/campaigns`). See `DOCUMENTATION.md`, section 31.
- **Messages to many leads: `leads.Config.Messages`.** One message to all leads in a stage: by email, or with one tap in WhatsApp for each. See `DOCUMENTATION.md`, section 31.
- **An inbox for partners: `support.NewInbox`**, a small screen for someone who answers their customers' help chat before the platform does: the conversations handed to them, a reply, *Solved*, and a button that passes one on with a note. `support.WaitingSince` says since when a customer waits. The full support screen shows why a conversation was handed over, and `sqlstore` now keeps to `TicketFilter.TargetPanel`. See `DOCUMENTATION.md`.
- **Training: `pkg/training`**, short lessons to read, with questions at the end that are asked until they are answered right, and how far each person is (golaravel's new `pkg/training`). See `DOCUMENTATION.md`.
- **Answers in the sales kit: `saleskit.KindAnswer`**, what to say when customers ask something, on a tab of their own.
- **Sales kit: `pkg/saleskit`**, one screen with everything someone needs to sell: messages to copy or send with WhatsApp, presentations and files to open. The app gives the ready ones, users write their own next to them (golaravel's new `pkg/saleskit`), and links and prices are filled in. See `DOCUMENTATION.md`.
- **Presentations for one viewer: `presentations.Options.Prepare`**, with `Deck.Map` to fill in texts such as names and today's prices, and `Library.UseAssets` for pictures kept elsewhere.
- **"Make with AI" in the brand studio: `brandstudio.Items.Picture`.** A new picture of the item for a leaflet, poster, post or banner, made from its photo in one of three looks and put into the form like an uploaded one. `PictureNote` says the price first. See `DOCUMENTATION.md`, section 26.
- **Buttons under form fields can make a file and ask first.** `forms.FieldActionResult.Files` puts a file into a file field as if the user had chosen it, and `forms.FieldAction.Confirm` shows a text to agree to, such as a price.
- **A screen for API keys: `pkg/apikeys`.** Customers who bought your API make and delete their keys (golaravel's `pkg/apikeys`), choose what each may do and when it ends. Whoever makes a key can read it for ten minutes. See `DOCUMENTATION.md`.
- **Buttons above a list that open a page: `Action(…).LinkTo(url)`** in `HeaderActions`, in the HTML and Flutter admin.
- `CheckboxList(…).Required()` can be followed by the list's own methods.
- **Profile completeness and a step-by-step form: `filament.NewSetupChecklist(id, label)`.** A dashboard notice shows how complete an account's profile is and what is missing; its button opens a page that asks for the missing things one step at a time, each a small form saved on its own. Whether a step is done is read from the app's own data, so values filled in elsewhere count too, and the notice goes away by itself. Drawn by the Flutter admin (`SetupChecklistPage`). See `DOCUMENTATION.md`.
- **Leads: `pkg/leads`**, the screens for golaravel's new `pkg/leads`. A list with "to do now", a board by stage, notes of calls and visits, WhatsApp with a message ready, offers, passing a lead on, and who to get back to on the dashboard. A user can be limited to the leads they are in charge of
- **Salaries: `pkg/payroll`**, the screens for golaravel's new `pkg/payroll`. Employees with their salary, allowances and sign-in; payslips made for a month at once, filled in and paid one by one or all together, with a PDF; salary advances; what is owed to EPF, ETF and the tax office and until when; and My payslips, where employees see only their own. Payments go into the books. See `DOCUMENTATION.md`, section 27.
- **Banners, roll-up stands, billboards and offers in the brand studio.** `Studio.Marketing()` has the three large sizes, in the centimetres the print shop gives, and tips about too many words or a small photo. Items can carry an offer's code and terms. The screen is now called "Leaflets & banners". See `DOCUMENTATION.md`, section 26.
- **Seasonal looks: snow at Christmas, lanterns at Vesak and five more, on top of a panel's own theme.** `panelthemes.Seasons` keeps which account gave which look to whom and until when, `panelthemes.SeasonScreen` is the screen to put them on, and `Panel.SeasonalLook` makes a panel wear them. The Flutter admin draws them, tells users when one arrives, and lets them hide it or turn it off for their whole account. See `DOCUMENTATION.md`.
- **Leaflets, posters and online posts in the brand studio: `Studio.Marketing()`.** Drawn from a product's photo, name and price in three looks and six sizes, with suggested words, prompts to copy into another AI, upload of a finished design, and a notice when the price has changed since the last download. Items can bring a sentence of their own (`Items.Texts`). See `DOCUMENTATION.md`, section 26.
- In the Flutter admin, `Color("primary")` header actions of a list without a create button are buttons with words, on phones too. They were icons, under a menu on phones.
- After an action with a form the Flutter admin says what the server answered (`SuccessMessage`, `ActionNotice`), as it did for actions without one. It repeated the button's words.
- `filament.CreateLink(panel, slug, fill)` links to a create form with fields filled in. A `/create` link now opens the form in the Flutter admin; it used to open the list.
- **Limit each user's screens: `Panel.ScreenAccess(fn)`.** For every resource and page the app answers whether the signed-in user doesn't see it, only sees it, or uses it in full. Read-only screens keep viewing and exports; adding, changing, deleting and every action are left out and refused, also for rows of a relation and for AI apps. It only takes away: a screen's own checks still apply. `Panel.AccessTo(ctx, slug)` tells widgets and pages the level. `TableAction.ReadOnly()` and `BulkActionDef.ReadOnly()` mark actions that change nothing, such as a PDF.
- **The Flutter admin tells people when a new version is out.** The panel could already answer `api/version`, but no client asked. Now a bar with **Reload** and **Later** appears when a release goes live while the admin is open, and installed apps offer or require their update by the rules of `Panel.AppUpdate`. It waits for open dialogs, and for pages that call `admin.updates.hold()`. See `DOCUMENTATION.md`. The web (HTML) panel doesn't show it.
- **Brand studio: `pkg/brandstudio`.** Customers make their company, business, secretary and director seals, address and Paid stamps, business cards, letterheads, envelopes and email signatures. They fill in a form, see the result and download files for a stamp maker, a print shop or Word. Every download is in the design's history. Drawn by golaravel's `pkg/brandkit`. See `DOCUMENTATION.md`.
- `infolists.ImageEntry(…).Large()` shows the whole picture across the card, on the web and in the Flutter admin.
- **A print studio: `pkg/printstudio`.** Customers choose what their receipts, invoices and labels show, where, in which words and sizes, add their own text and QR codes, and see the result beside it. It edits golaravel's new `pkg/printdesign` designs; the app draws them and keeps them. `PrintStudioPage` is its screen in the Flutter admin. See `DOCUMENTATION.md`.
- `TenantSettingsConfig.Hide` leaves settings out of the tenant settings page because another screen changes them.
- **The Flutter admin as a desktop app: `flutter/gofilament_desktop`.** `GoFilamentDesktop(name:, panelPath:, pages:)` asks for the panel's address once, opens links in the browser and prints receipts and labels by itself, without TraySpool installed. `linkBase` completes links and pictures a panel sends as paths, outside a browser. See `DOCUMENTATION.md`.
- **Printing without the print dialog in the Flutter admin.** `Printing.instance.printPage(html)` prints a page made by golaravel's `pkg/printing` straight on the right printer through TraySpool, and with the browser's dialog on devices that do not use it. `PrintersPage` is the screen where people pick each printer's model, see what will come out, and print a test. `PrintRoll` builds a receipt in the app, for tills that sell offline. See `DOCUMENTATION.md`.
- **Filters in the column headings, as in a spreadsheet: `Table.ColumnFilters()`, or `Panel.ColumnFilters()` for every list.** A button in each heading opens that column: sort it either way, tick its values with how many records have each, search a long list of values, or give a range or a piece of text. Every `AdvancedSearchable` column gets one without being declared; on a resource their values reach `OnList` as advanced search rules. The web panel and the Flutter admin draw the same, and on a phone one button lists the columns. It takes the place of the row of filters and of the refined search, whose rules in saved views and links keep working. Values are counted when a column is opened. Reports have it without a setting. See `DOCUMENTATION.md`.
- **"Has a value", "Empty" and picking a range from the table.** The from and to of a column heading's filter also ask for the rows with a value or those without; for figures, zero counts as without. A small button in From and in To steps the window aside so that the value is taken by clicking a cell of the column. In the web panel, the Flutter admin and the tables of `pkg/reports`. A range filter's value can now be `"from,to,filled"` or `",,empty"`: `Rules` and `Matches` of `RangeFilterDef` answer both, with the new advanced search operators `has_value` and `no_value` for figures. A resource's `OnList` gets them as advanced search rules; a `Report` that reads a range with `Bounds` instead of `Rules` should also look at `State`.
- **A column's text filter can take its text from the table.** The small button of From and To is now also in the box of text columns, such as a name: click it, click a value in the column, and the list is searched for that value. In the web panel and the Flutter admin.
- `Table.ListValues("city")` lists every value of a text column with its count in the heading's filter, to tick, in place of the text box. Off unless asked for: every matching record is read each time the filter is opened, so give large tables `FacetCounts`.
- **Tables of `pkg/reports` sort and filter by column** in the browser, with values and counts, once they have three rows. A total that adds up its column follows the rows shown. `Table.Plain()` turns it off.
- **`reports.LiveList(url, first)`** puts a resource's or report's list, with all its tools, inside another screen. Any list answers with only its table for `?_embed=1`.
- `tables.TextFilter(name)`, `RefinedFilterDef.LabelUsing(fn)`, and `Report.HiddenFromNavigation()`. The list API answers `?_filter_values=<filter>` with a filter's values and counts.
- **Website visitors: `pkg/visitors`** for golaravel's `pkg/visits`: where people stop, where they come from, what they look at, and each visitor's path with the option to delete it. See `DOCUMENTATION.md`.
- `SelectFilterDef.OptionList(...)` keeps a filter's choices in the order given.
- **Taking payments for customers, both ways.** `pkg/wallets` is the screens for golaravel's `pkg/wallet`: payments arrive in the platform's gateway account, owners see their balance, bank details, payouts and refunds, and staff see every wallet and set the rules. `pkg/merchants` is the screens for `pkg/payment/merchants`: customers apply for a gateway account of their own, and staff enter its keys once it is open.
- `payments.Fields` and `payments.FieldValues` turn a gateway's fields into form fields and back.
- **Themes for the panel itself: `pkg/panelthemes`.** Two screens let customers choose how their admin looks: ten ready-made themes, themes of their own, or one an AI writes from a few words. An account can also choose the look of the accounts below it (a distributor for its resellers, a reseller for its customers). Colours are moved just far enough to stay readable. The same screens are tools for an AI connector. See `DOCUMENTATION.md`.
- **`Brand` can colour more of the panel:** `NeutralColor`, the side menu (`SidebarColor`, `SidebarTextColor`), the top bar (`TopbarColor`, `TopbarTextColor`), the side menu in dark mode, and `FontFiles` to load a font from files. `Brand.WithTheme(theme)` puts a golaravel `paneltheme.Theme` on a brand. Both the web panel and the Flutter admin draw them.
- `Resource.RefreshesPanel()`: after a change on this resource the Flutter admin loads its look and menu again, without a restart.
- The Flutter admin has a colour picker for `ColorPicker` fields: ready colours, hue, strength and lightness, or a typed code. It was a plain text box.
- Pictures in the Flutter admin can be `data:` addresses. `colors.NeutralFrom(hex)` makes a set of greys with a tint.
- **A panel can open on a page of its own: `Panel.StartPage(id)`.** The Flutter admin shows that `FlutterPage` instead of a dashboard, for a panel that is mostly one screen, such as a delivery driver's jobs.
- **Choices with pictures:** `forms.Option.Image`, or `OptionImages(…)` for fixed options, makes `Radio` and `CheckboxList` show their choices as cards with a picture, name and description. `Radio(…).OptionsUsing(fn)` loads its choices per request, as on `CheckboxList`. `forms.CopyText.Image` does the same for the texts of a `FieldAction`. Drawn by the Flutter admin; the web panel keeps the plain list.
- **Accounting screens (`pkg/accounting`)** for golaravel's new `pkg/books`: journal with money in and out, bills, transfers and manual entries, accounts and balances, month by month, profit and loss, balance sheet, trial balance, exchange rates, closing a period, and two dashboard widgets. One set of books per owner. See `DOCUMENTATION.md`.
- **AI connectors, partners in client workspaces:** `MCPDelegate.AlwaysTools` picks which client tools `Always` offers
  before there is a grant. Someone with several roles in one workspace can now use the tools of all of them; before,
  only the newest role's worked.
- **The Flutter admin's page carries the request's brand** (`BrandUsing`) before the app starts: browser tab title, favicon, home screen icon, link preview and the loading screen's name, icon and colour. It used to show the platform's until the app ran, and messaging apps never saw another. `Brand.ShareImageURL` is the link preview's picture, in the web panel too.
- **Workflow maps can place any screen by its slug: `filament.MapScreen(slug, block)`.** For screens from other packages, or registered after the map. Slugs the panel has no screen for are left out with their arrows; `WorkflowMap.ScreenSlugs()` lists them for a test.
- **Row actions on records nobody may edit: `RelationManager.ActionsOnReadOnlyParents()`.** The actions of a relation's rows then need only the right to see the parent record, plus their own `Authorize`, such as confirming a payment on an invoice. Without it they still need the right to edit the parent.
- **Report pages: `filament.NewReport[T](slug, title)`** (`panel.Page(…)`). A report with a page of its own that works like a resource's list: search, filters with counts, refined search, sorting, grouping, column choice, saved views, page size, a row with the totals of everything that matches, and a download of every matching row in the columns chosen. The app's queries do the work (`Rows`, `Totals`, `FacetCounts`), one page at a time. Its columns are `tables.ReportColumn`. Web panel only. See `DOCUMENTATION.md`.
- **Web lists have the Flutter admin's tools:** refined search (rules on any `AdvancedSearchable` column, joined by and / or), a page size from `PerPageOptions`, and a sort menu where rows are cards. Search, sorting, filters and paging keep each other.
- **`Panel.RememberColumns(store)`** keeps the columns each user chooses in web lists on the server, so they are the same on every device and in downloads. Saved views hold their columns too.
- Web tables: `RowURL`, `RowClass`, `TotalRow`, `SearchPlaceholder`, and `FoldCards(n)`, which puts the rest of a card behind More. `RefinedFilterDef.OptionList` keeps its options in the order given.
- **`reports.Table` rows become cards** on a phone (from four columns) and a tablet (from five) instead of scrolling sideways.
- **Buttons under form fields: `forms.FieldAction`** (`forms.Textarea("description").Actions(…)`). `Run` gets what the user has typed so far and answers with values to fill in (the user can undo, and still has to save), a dialog of texts to choose from and copy, or a message. It needs the right to create or edit the record. Drawn by the Flutter admin; the web panel leaves the buttons out.
- `CheckboxList(…).OptionsUsing(fn)` loads its choices per request, in order, and has `HelperText`.
- **A screen that sorts a long list: `pkg/sorter`.** `panel.Page(sorter.New(sorter.Config{…}))` in Go and `SorterPage` in the Flutter app put GoLaravel's `pkg/sorting` in front of the user: an AI writes the rules or the user does, the screen shows every group and label they would make, the user unticks what's wrong, runs it and can undo the run. The app gives it a `Store` (its list, how to run, how to undo), who may use it, an optional notice for accounts that don't have it, and the AI. A run is refused when the list changed since the preview. A proposal runs in the server's memory: a restart ends it, and with several servers its user must stay on one.
- **`Resource.AfterImport(label, page)`** puts a button in the result of an import that opens a Flutter page, for users who may see that page.
- `filament.ClientRouter`: a panel page brings the API of its own Flutter screen, behind the panel's sign-in and the page's own visibility.
- **A number in the top bar: `Panel.TopbarMeter(fn)`**, for the credits a tenant has left, say. Pressing it shows its details and links. Works in the web panel and the Flutter admin, which reads it from `GET api/meter`; `schema.topbar_meter` says it is on.
- **AI credits (`pkg/aicredits`)**: the screens for selling AI use with golaravel's `pkg/ai/credits`. `CustomerScreens(panel)` shows customers their balance, every AI call in tokens and credits, and the credits they got. `OperatorScreens(panel)` shows the real tokens and cost by customer, and sets the profit and the packs for sale; operators can give credits. See `DOCUMENTATION.md`.
- **Setup steps for customers' own domains: `infolists.DomainSetup`.** It shows where to add the DNS records and each record with copy buttons, from GoLaravel's new `pkg/customdomain`.
- `BaseResource.ViewAfterCreate()` opens a new record's view page after it is created, and `infolists.Section` takes a `Description`. The Flutter admin needs this version for both.
- `infolists.BadgeEntry` takes `Labels`, as badge columns do.
- **A bulk action can open a page for the selected records: `BulkActionDef.URL(fn)`.** `fn` gets the selected IDs and returns the address, for example one print page for several orders. Works in the Flutter admin and the web panel. It needs the right to see the list; add `RequiresFeature` for a further permission. `BulkActionDef.Icon` sets the button's icon.
- **The help chat knows what is on your screens: `filament.GuideDetails`.** Set it as `guide.Config.Details` next to `GuideCanOpen`, and the assistant reads a dashboard's widgets, a list's columns, filters and actions or a form's fields before it asks. It sends names, never values.
- **Help chat, from GoLaravel:** the assistant's questions come as a card with answers to tap, a **Requests** tab shows how far each reported problem or feature is, and Shift+Enter starts a new line.
- **Ticks in support conversations.** Staff replies show one tick (sent), two (delivered) or two blue ones (seen), and customers see the same for their messages. `sqlstore` keeps them; nothing to migrate.
- **`Infolist.Poll("5s")`** refreshes an open view page, in the web panel and the Flutter admin. Support tickets use it, so a customer's next message appears without reopening the page; the ticket list refreshes every 10 seconds.
- `TimelineItem.State` draws the ticks on any timeline.
- Desk: the developer screen has an **In progress** tab and a **Start** action for GoLaravel's new `in_progress` state.
- **The Flutter admin opens without the server: `Panel.Offline()`.** The browser keeps the app, and the app keeps the panel's description for the signed-in user, so pages that hold their own data on the device go on working, such as a till. A banner says so until the server answers again. App pages get `AdminController.offlineStore` (outlives a sign-out: unsent work), `userStore` (emptied at sign-out: copies of what the user may see), `isOffline` and `reconnect()`. See `DOCUMENTATION.md`.

### Fixed
- **Web forms: an unticked switch is saved.** A browser doesn't send an unticked box, so a switch could be turned on but never off, and the last tick of a checkbox list could not be taken away.
- **Web forms: a checkbox list ticks what is saved**, also when the record holds a type of its own or a list read from JSON. It showed every box unticked, and saving then cleared it.
- **Web forms: the hint and the error show under every field.** Selects, dates, times, radios, checkbox lists and code fields left them out.
- Web pages in another language: the text of a column with only a `Value` function stays as it was typed. It could be translated, such as a branch called "Settings". `Panel.WordKeys` still marks a column as wording.
- Web pages in Arabic: a menu with an entry such as "Form #" is translated entry by entry. The entries before it stayed in English.
- **Web forms: a select with `Multiple()` takes several choices.** It showed a plain dropdown with none of the saved choices picked, so saving lost them. The choices are now a list to tick, and unticking all of them saves an empty list. With `SearchUsing` the web lists the saved choices and the first 50 matches.
- Web forms: when a `Live` field changes the choices of radios or checkboxes, their labels change too.
- Web forms: a field shown by a switch (`VisibleWhen("active", "true")`) is saved. Its value was dropped.
- A question before an action may have an apostrophe in it ("Don't you need it?"). It broke the button.
- **A record's view page shows its badges and statuses in the reader's language**, as the list does.
- **Lists on a phone: a row with more than three buttons shows them under its text.** They stood beside the title and squeezed it to one letter a line.
- Lists show the picture of an optional field (`*string`); the address was the pointer's, and an empty one showed as a broken picture.
- `filament.FromContext` works wherever a form's fields are looked up: in a select's `SearchUsing`, and in `RequiresFeature` for uploads and deletes.
- `api/version` no longer says `force_reload` to a client that already runs the newest build, and answers installed apps by the rules of `Panel.AppUpdate`, which it ignored.
- An empty `ColorPicker` in the web panel is saved empty. It was saved as `#6366f1`.
- **Presentations: big figures are no longer cut off by their cards.** On a `stats` slide the numbers now shrink to fit, and four or more long ones ("LKR 300,000") use more of a wide screen. With reduced motion switched on, slides no longer shrink further than they need to.
- Web lists show the page size the table sets (`PerPage`). They always showed 15 rows. `perPage` in the address goes up to 500.
- Sorting a web list or clearing its search no longer drops its filters, grouping and page size.
- **Flutter admin: pickers in the rows of a repeater.** A select searched on the server (`SearchUsing`) showed the record's ID in a text box; it is now the same picker as elsewhere, and saved values show their name. The edit form's `option_labels` carry them as `<field>:<value>`. Update the Go module and the Flutter package together.
- **No white page and no second loader while the Flutter admin starts.** The loading screen (`Panel.FlutterLoading…`) stays until the admin, the sign-in or an error is on screen. Update the Go module and the Flutter package together to get it.
- **Help chat, from GoLaravel:** "A person from the support team will answer here." keeps its place in the conversation, so the person's reply comes below it. It used to stay under every later message.
- **Reloading the Flutter admin no longer downloads the whole app again.** GoLaravel sends it compressed and browsers keep it until it changes.

### Changed
- **Press and hold a row to keep it marked**, in web lists and in the tables of `pkg/reports`, with a mouse or a finger. The press does not open the record. Holding it again, holding another row or Escape takes the mark off.
- **Narrow or full-width columns: a button in the toolbar of every web list**, beside the row height one. Narrow makes each column as narrow as its longest word; full width, the usual state, keeps headings on one line. The choice is remembered in the browser.
- **Report pages scroll sideways on a computer.** Columns no longer squeeze to fit, headings included: with many of them the table scrolls and its first column stays in view. The scrollbar of a wide web list sticks to the bottom of the window until the end of the list. Phones and tablets keep their cards.
- Flutter admin: the fields of a repeater's row sit side by side, as many as `Grid(n)` says and the width allows. They were always one below the other.
- The Flutter admin's help button sits in the bottom corner on wide screens. Lists leave room for it at the end of their pagination bar.
- Requires GoLaravel's request steps, `ask_user`, message ticks, `flutter.Options.FS`, `AppLoading`, `pkg/sorting` and `pkg/seo` (newer than v1.45.0), in Go and in the Flutter package.
- **A radio field shows its label and every choice in full** in the Flutter admin. It was a closed list, which cut a question off on a phone. `select` stays a list.

### Fixed
- View pages show the value of nullable fields (`*string`, `*time.Time`) instead of a memory address.

## [v1.95.0] - 2026-12-23

### Added
- **Sidebar groups that open and close: `Panel.CollapsibleNavigationGroups()`.** Groups start closed, the one with the current screen is open, and each device remembers what its user left open. Works in the Flutter admin, on phones and on the icon rail (one icon per group), and in the web panel.
- **`Panel.NavigationLayout(filament.NavGroup(…))`** arranges the whole sidebar in one place, with folders inside groups. It can also place screens from other packages.
- The schema's navigation items carry `id` and `folder`, and its groups `icon` and `collapsible`.
- **One desk on several panels.** `desk.Screens(panel, desk)` puts the desk screens on further panels, so shop owners approve their staff's requests in the shop's admin and the operator works the same queue in theirs. `desk.Config.UserID` names the signed-in user in the desk's records, for panels whose users come from different tables or whose IDs repeat; `desk.Config.NavigationGroup` renames the "Desk" group.

### Fixed
- **The Flutter sidebar follows `NavigationSort`.** It listed an app's Flutter pages first and then the resources in the order they were registered, whatever their sort. Menus of existing panels may change order. Update the Go module and the Flutter package together to get it.
- Groups missing from `NavigationGroups` are listed by name. Their order changed from request to request.
- An approver of a stage who is the developer too sees that stage's waiting work in My work, not only the developer's.
- An open help chat no longer holds the request's database session (`database.Session`): its live updates end the session once the user is known.

## [v1.94.0] - 2026-12-23

### Added
- **AI apps can create and change records, where a resource opts in.** `.MCP(MCPCreate(…), MCPUpdate(…), MCPRelations(…), MCPActions(…))` adds `<slug>_form` (fields, choices, current values), `<slug>_create`, `<slug>_update`, `<slug>_related_list` / `_related_save` and `<slug>_action`. They need AI change on the permission and use the panel's own checks, form rules and handlers. Unknown, hidden or not-applicable fields are refused with the reason; passwords, uploads and deletes are never offered.
- `MCPOptions.SettingsPermission` adds `settings_get` and `settings_update` for the tenant settings page, without the settings that decide what AI apps may do.
- `MCPOptions.ChangeFailed` is called when a tool that changes records fails, for apps that must roll the request's transaction back.
- `MCPDelegate.ListTool`, `Label`, `Tools` and `Always`, and `DelegatedAccess.Refuse`, for delegates other than partners.
- **A panel's own web login page: `Panel.LoginPage(filament.LoginPage{…})`.** Two layouts beside today's card: `LoginSplit` (artwork beside the form) and `LoginCover` (artwork behind it), with a headline, a picture or your own HTML / SVG as the artwork, colours, a self-hosted font, the page's words and links under the form. The forgotten password, two-factor and registration pages follow the layout. A panel that does not call it keeps the card.

### Fixed
- **`AfterStateUpdated` runs in action forms and in repeater and builder rows on the web.** In a row, the hook's form is that row, so `SetState` and `GetState` use the row's own fields; the new `Form.Parent()` is the whole form, for a total outside the rows.
- **A related-record table's own actions work on the web.** Row actions with `Handle` were left out of the table; they now open their confirm / form page, run, and come back to the same tab, search and page with their message. Link actions, a table's own `EditAction` / `DeleteAction` (label, `Visible`, `Authorize`) and `RelationAction` header buttons are shown too. Delete Selected and Export Selected run on the ticked records; bulk actions a relation cannot run, and table header actions, are no longer shown there. Changing anything needs the right to edit the parent record; an export needs the right to see it.
- Row actions of a relation without `OnFind` run, in the API too: the record is looked up with `OnList`.
- "Select all rows" ticks the rows of its own table only.

## [v1.93.0] - 2026-12-23

### Fixed
- **Web form controls that did nothing without Alpine.js**, which the panel never loaded: wizard steps, form tabs, repeater and builder rows (add, remove, move, fold), the rich text and Markdown editors, tags, the colour picker, upload lists and previews, and the activity timeline's search and "Show Changes". They run on `filament.js`; nothing needs to be added to an app, and a strict `script-src` without `unsafe-eval` works.
- **Files sent with a web form are stored.** Before, only the file's name reached `OnCreate` / `OnUpdate` and the file was dropped. They now go through the same checks, disk, directory and clean-up as uploads from the Flutter admin, in tabs and repeater rows too; an edit keeps, replaces or removes the files a record has. When a field's disk is not set up, the handler still gets the file name and can read the request itself.
- **A web form refused by validation keeps its Save button**, its heading and what was entered, picked files included, and opens at the first step or tab with an error.
- `KeyValue` was a placeholder on the web and saved nothing; tags loaded from JSON were lost; `VisibleWhen` now works inside steps, tabs and repeater rows; moved repeater rows are saved in their new order.
- Stored values are escaped in every form control, and the editors clean HTML before showing it.
- **"New" and "Edit" of related records work on the web.** Their Save buttons submitted the parent record's form, and Edit led to a page that did not exist. Each window now has its own form, stores its files, and comes back to the page and tab it was opened from. A refused save opens as a page with what was entered and its Save button; a record someone else changed meanwhile offers Overwrite.
- **`Live()` fields no longer save while the user types on the web.** Every keystroke was sent to the form's save address: it created a record on a create page and updated it on an edit page. The save addresses now answer these requests with the recalculated form and never save. `AfterStateUpdated` runs (also for fields in tabs), the debounce is honoured, and the page takes over only what the hook changed, so the focus, picked files and other entries stay. Live fields in forms of actions no longer run the action while typing; their hooks do not run there. `Form.LiveUpdates` turns this on for an app's own form page.
- **Search, sorting and paging of related-record tables work on the web.** Their links led to an address without a page. They now stay on the parent record, only the tables are redrawn (entries in the record's own form are kept), each table has its own `rel_<relation>_…` parameters in the address, and saving a related record comes back to the same search and page. `Table.Embed` does this for a table on any page.
- New, Edit and Delete of related records are shown only when the relation manager has a handler for them.

### Security
- **Changing related records on the web checks the parent record's rights**, as the API already did. Before, someone who could open the record could create, edit or delete its related records by sending the request themselves.
- Stored password values of related records are no longer written into the web page.

### Changed
- **GoLaravel v1.45.0, under its new module path (breaking)**: GoFilament now imports `github.com/hmmdlthf/golaravel` instead of `github.com/golaravel/golaravel`. To upgrade an app, change the same path in its imports, remove the `replace` line for the old path from its `go.mod`, and run `go get github.com/hmmdlthf/golaravel@v1.45.0`. Other packages the app uses that share GoLaravel types with GoFilament, such as plugins, need a release on the new path too.
- The markup of these controls uses `data-` attributes instead of Alpine expressions. Tests that match the old markup need the new markup.

## [v1.92.1] - 2026-12-22

### Security
- **A failed two-factor lookup no longer signs the user in**: when `Accounts.TwoFactorSecret` returned an error (a database outage, say), the user was treated as having two-factor off, and the password alone signed them in. Every sign-in (web, API, code, link, social, AI connector) now answers `503` instead, and the account screens no longer show two-factor as off; `two_factor_enabled` is left out of `GET <panel>/api/account`. **Check your `TwoFactorSecret`**: for a user without two-factor it must return `"", nil`, not an error such as `sql.ErrNoRows`, or they can no longer sign in.
- **A failed email verification lookup no longer counts as verified**: when `Accounts.EmailVerified` returned an error, an unverified user could use the panel and connect AI apps. With required verification (the default) the panel now answers `503` until the lookup works, AI connections are refused, and `email_verified` is left out of API answers. With soft verification people keep their access to the panel. Return an error only when the answer is unknown, and `false, nil` for a user with nothing stored.
- **Login limits hold while the rate limit store is failing**: failed sign-ins that golaravel's rate limit store (Redis, say) cannot record are counted in the process, instead of not at all. The limit is then per process.

## [v1.92.0] - 2026-12-22

### Changed
- **The web panel looks like the Flutter admin.** Same frame (sidebar with an icon beside each entry, logo and name together, page title in a 60px top bar, round account button), same dashboard cards, lists, forms and sign-in, in light and dark, right-to-left, and on phones and tablets. Colours stay each panel's own; class names, `--primary-*` / `--gray-*` variables and render hooks are kept, so an app's own styles still apply. The Flutter admin is unchanged.
- **Row actions are icons** (with a tooltip and a name for screen readers); the bulk bar shows only while rows are ticked; a filter is a chip; chart periods are buttons instead of a dropdown. Tests that match their exact markup need the new markup.
- **`SidebarCollapseModes` and `SidebarDefaultMode` work on the web panel** (full, icons only, hidden), as in the Flutter admin; each device remembers its choice.
- The stock sentences under list, create and edit titles ("Manage all … in your database.") are gone.
- Restore and Force delete row actions show only on rows in the trash.

### Added
- **`pkg/icons`**: 194 outlined Material icons (Apache 2.0) drawn inline by the web panel. `Icon(...)`, `NavigationIcon(...)` and action icons take the same Heroicons-style names as the Flutter admin (`heroicon-o-users`, `users`) or a Material name (`payments`); an `<svg>` string still works.
- **Roboto ships inside GoFilament** (Latin, Latin Extended, Cyrillic, Greek; OFL), so the panel's font needs no other site. A panel's own `Font` wins.

### Fixed
- **Web controls that did nothing without Alpine.js**: the Columns menu (and columns hidden by default), the language and tenant menus, and the tabs of related records, whose tables never showed. An app that loads Alpine keeps driving them with it.
- **The row switch in right-to-left pages** drew its knob outside the switch.

## [v1.91.0] - 2026-12-20

### Added
- **Choosing a report table's columns**: `reports.Col` takes a `Key` and `Optional`; `Table.Choose(keys)` shows the chosen keyed columns (unknown keys are ignored; with none, every column that isn't `Optional`), `Table.Visible()` lists them, and `Table.Picker(path, param, q)` adds a Columns control above the table that keeps the page's other query values. `reports.ParseCols(q, param)` reads the choice back. Columns without a key are always shown, so existing tables are unchanged. The CSV and Excel downloads hold the shown columns only. See "Choosing a report table's columns" in `DOCUMENTATION.md`.

## [v1.90.0] - 2026-12-20

### Added
- **Help chat and walkthroughs in the web panel**: a web-engine panel with support turned on shows GoLaravel's chat widget on every signed-in page, in the page's language, and runs the assistant's walkthroughs on its pages when the panel has `SupportGuide(g)`. Tickets are shared with the Flutter admin's `<panel>/api/help`. See "Help chat and walkthroughs in the web panel" in `DOCUMENTATION.md`.
- **`<panel>/help` and `<panel>/help/guide`**: the chat and guide for the panel's own pages. Session cookie sign-in, no CORS headers; a request that changes something must come from the panel's origin with its CSRF token, else `403`. Web-engine panels only.
- **The walkthrough screens' addresses on web panels**: `<panel>/resources/<slug>` and `<panel>/resources/<slug>/new` show the list and the create form, with the same checks, on panels with support turned on. A panel with a resource or page slugged `help` keeps it and gets no web chat.
- **Walkthrough marks (`data-guide`) on web controls**, with the Flutter admin's names: sidebar links, list search, New, header actions, tabs, filters and first-row actions, form fields, Save and Cancel, and the record view's Edit. Action links other than plain navigation are marked as commits, password fields as private.
- **Agents reply from the support ticket page**: the ticket's view page shows the conversation (an infolist timeline, also on the Flutter view page), and a **Reply** row action on live, open tickets posts the signed-in agent's message to the customer's chat, which shows it live. See "Conversation and replies" in `DOCUMENTATION.md`.
- **Runnable row actions on the web view page**: beside Edit, each opening its confirm or form page and coming back to the record.
- `tables.Table.GuidePrefix`, `forms.WithGuidePrefix`, `forms.MarkField`, `forms.ValidGuideKey` and `NavigationItem.GuideKey`, for marking your own pages.

### Changed
- The support resource's **"View & Reply" row link** (to a hard-coded `/admin/support-tickets/<id>`) is replaced by the built-in View action and the Reply action above.
- **`Panel.VerifyCSRF` also accepts the `X-XSRF-TOKEN` header** (sent by GoLaravel's chat widget and guide), after `X-CSRF-TOKEN` and before the `_token` form field.
- Web pages' sidebar links, resource tabs, forms and tables now carry `data-guide` attributes; tests that match their exact markup need the new attributes.

### Fixed
- **The help chat stopped answering after a boosted page change**: the swap put in a fresh chat element that `widget.js` never bound, so the chat button did nothing. The swap now keeps the chat element (it stays open and connected), and while a walk runs, pages load in full so the guide picks the walk up.
- **A walk stopped on a row action's confirm page**: the page had no marks. Its fields, run button and Cancel are now marked `action.<slug>.<action>.<field>`, `.run` and `.cancel`.
- **The help chat showed a `filament.PanelUser` by its login** ("cara") instead of its `Name`, and without its email: it read only `GetName()` / `GetEmail()` methods. It now uses `filament.UserLabel` (exported, was `userLabel`), which also reads `ToMap()`.
- **`tables.ViewAction` linked to `<record>/view`**, which has no route (404); it opens the record's page.
- **Infolist text and timelines are readable in dark mode**: their colours come from `filament.css` classes (`filament-entry-value`, `filament-timeline-title`, `filament-timeline-body`) with dark-mode rules, instead of an inline dark grey.

## [v1.89.1] - 2026-12-19

### Fixed
- **Report popovers with wide tables**: a table too wide for the panel now widens it to the table's natural width, up to the page, instead of scrolling sideways or squeezing its first column a word to a line. Panels are placed within the page's own width, so they no longer sit under its scrollbar.

## [v1.89.0] - 2026-12-18

### Added
- **Report popovers** (`pkg/reports`): `Info(title, body)` is an ⓘ button that opens an explanation on click; `Popover(trigger, title, body)` opens one when the mouse rests on any text, on a tap or on Enter; `PopoverURL(trigger, title, url)` fetches its panel from the server the first time it opens, with "Couldn't load this." and a retry when that fails. `Tile.Info` gives a stat tile its ⓘ, outside the tile's link. See "Report popovers" in `DOCUMENTATION.md`.
- **The agent desk on Flutter panels (slice 5b)**: My work, Team, Approvals, Developer, Boundaries, Refusals and the assignment entries on the support ticket screen now work in the Flutter admin, as ordinary resources. The support chat and walkthroughs in the Flutter admin follow in slice 5c (below).
- **Infolists in the client API**: `GET /api/resources/{slug}/{id}` now answers `infolist` (entry maps: text, badge, icon, image, repeatable, section, audio, timeline, assignee, sources; no HTML) and `row` (`update`, `delete`, `actions`, `links`). Entries describe themselves through the optional `infolists.APIEntry` interface; entries that don't are sent as `text` from the record field of the same name. See "Infolists in the client API" in `DOCUMENTATION.md`.
- **`GET /api/resources/{slug}/{id}/audio/{name}`**: serves a recording on demand (`?index=i` for several). Rights are the resource's Find as the user, so a record the user may not open is `404`. `data:` sources are decoded and served, `http(s)` sources answer `302`, only `audio/*` is served (else `application/octet-stream`), with `nosniff` and `Content-Security-Policy: sandbox`.
- **Schema and list answers carry more**: each schema resource has `has_infolist` and `badge`; list answers have `badge` next to `poll`; `row_meta[id]` has `display` (computed column text) and `audio` (`{column: {url, mime}}`).
- **Desk entries as data**: "Assigned to" (`assignee`), "Assignment history" (`timeline`) and the Approvals sources (`sources`, with words and a recording URL) reach API clients.
- **Flutter record view page**: a resource with an infolist opens a view page (entries drawn by type, row actions, Edit, Delete, relations), with an audio player that fetches nothing until play and shows "Can't play this recording here" with Download when it can't. The edit form has a View button.
- **Flutter resource tabs**: the tab bar with labels and badges on lists; the first tab applies from the first fetch and the active tab is saved with saved views.
- **Flutter list polling**: lists with `poll` refresh on that interval with `X-Filament-Poll: 1`, skipped while rows are selected, a dialog or route is above the list, or the app is in the background.
- **Flutter notices**: run messages show as info notices, a `409` conflict shows its message as a notice and reloads, and cells use computed labels from `row_meta[id].display`.
- **Flutter navigation badges and in-app links**: the side navigation shows each resource's badge and updates it from list polls; panel links such as My work's `open` open the record in the app.
- Flutter admin dependency: `audioplayers`.
- **Audio endpoint `link=1`**: `GET /api/resources/{slug}/{id}/audio/{name}?link=1` answers an `http(s)` source with `200` `{"url": "<source>"}` (`Cache-Control: private, no-store`) after the same rights check, instead of the `302`, so a client that must not follow a redirect with its credentials can play the URL itself. `data:` sources are served as bytes as before; without `link=1` nothing changes.
- **Help chat and walkthroughs in the Flutter admin (slice 5c)**: a support-enabled Flutter panel shows a floating help button that opens GoLaravel's support chat (a corner window on wide screens, a full-height sheet on phones), with a fresh chat per user, tenant and language. The assistant's walkthroughs open admin screens and highlight the admin's own controls, stopping before anything that saves, sends or deletes. See "Help chat and walkthroughs in the Flutter admin" in `DOCUMENTATION.md`.
- **`<panel>/api/help` and `<panel>/api/help/guide`**: each support-enabled panel mounts GoLaravel's chat and, with `Panel.SupportGuide(g)`, its guide. Bearer token only (cookies are ignored), with the panel API's CORS headers and preflight; every refusal answers `401`. Tickets are kept apart per panel (`UserKey` is `<panelID>:<user>`). `support.SetDefaultService` must be called before the panels are registered.
- **`Panel.EscalateTo(panelID)`, `GetEscalationTarget()` and `filament.SupportParent`**: choose the panel that receives a panel's live escalations; `TenantAdminSupport(id)` sets the same target. `SupportParent` is installed as the service's parent hook; an app's own `SetParent` called after the panels are registered wins and may fall back to it.
- **`filament.GuideScreens` and `filament.GuideCanOpen`**: the walkthrough screens of a set of panels (dashboard, resource lists, create forms, Flutter pages) and the rule that only lets a walk open what the panel's own visibility rules allow.
- **Schema keys `support.chat_url` and `support.guide_url`**, absent when the mount is off.
- **Example**: `examples/desk` adds a `shop` panel (user `cara@desk.test`, token `tok-cara`) whose help chat escalates to the desk, and a guide with both panels' screens.
- Flutter admin dependency: GoLaravel's Flutter package (`golaravel`, v1.43.0).

### Changed
- **Flutter admin requirements**: the package now needs Flutter 3.38 or later and Dart 3.10 or later; `file_picker` moved to ^12, forced by GoLaravel's `flutter_secure_storage`. The Linux desktop build needs the gstreamer development packages. The Android build was not checked in this slice.
- **Deprecated**: the `<panel>/api/support/*` routes keep working; new clients should use `<panel>/api/help`. On a panel whose help chat is mounted, their escalations now also go through `SupportParent`, so they reach the panel's escalation target (a `TenantAdminSupport(id)` panel's escalations go to `id`).
- **Flutter: on desktop tables, tapping a cell now opens the record** (the view page or the form); the checkbox selects. Resources with an infolist open the new view page from a row tap (table, cards, grid and board), a panel link or a deep link instead of the read-only form, unless the row denies view (`row_meta[id].view: false`); no `view` table action is needed. `/edit` always opens the form. The view page leaves out a link action that points at the page itself (e.g. the desk's Reply).

### Fixed
- **Client-API list rows carry the keys clients read**: a row whose JSON has no `id` (or `ID`/`uuid`) now gets `id` set to the id `row_meta` is keyed by, and a column whose name is not a key of the row gets the record's value under that name (zero values, recordings and computed columns whose text is in `row_meta[id].display` are left out). Rows that already carry these keys answer as before. Fixes blank rows for the desk screens (My work, Team, ...) in the Flutter admin.
- **Feature-gated-off columns no longer leak through the client API**: `ValueUsing` values and image links of a column whose `RequiresFeature` gate fails were evaluated before the table's gates applied, so the first row of a client-API list page could carry them. `HasContextColumns`, `ContextColumnValues` and `ImageURLs` now leave gated-off columns out.
- **Flutter: custom row actions on desktop tables**: a resource whose only row actions are custom (the desk's Take, Hand over, Reassign, Open) now gets the actions column on desktop tables; before, those actions showed only on phone cards and the grid.
- **Flutter: badge cells with only a computed label** (`row_meta[id].display`, e.g. My work's Kind) now show the label in gray instead of an empty cell.
- **Flutter: list robustness**: table rows whose id is missing or repeats are no longer keyed alike (a duplicate key made the table fail, with a null check in release builds), and long column labels on phone cards wrap instead of overflowing.
- **Flutter web: changing the URL hash while the app runs no longer crashes**: back/forward, a typed hash (e.g. `#/resources/support-tickets`) or a link reached `Navigator.pushNamed`, which had no named routes and threw ("Null check operator used on a null value" in release builds). The app now closes what is above the shell (a record view, a full-screen page, a dialog) and moves the shell to that screen with the same mapping as panel links; an unknown path changes nothing and puts the current hash back, and a path pushed before sign-in (or while the schema snapshot is shown) opens once it can.
- **Flutter web: recordings stored at http(s) URLs play**: the player asked for the recording and followed the server's `302` by hand, which a web build turns into a fetch error. It now asks with `link=1` and streams the answered URL directly, with no panel credentials; redirects are never followed.
- **Flutter: a failed reload after a row action is no longer silent**: the list and the record view keep what is on screen and show the error notice "Could not refresh. Please try again." (the list used to replace its rows with the error screen, the view showed stale data without a word). The row action dialog's fallback words are translated.

---

## [v1.88.0] - 2026-12-15

### Added
- **Agent desk (`pkg/desk`)**: assigns support conversations handed off to staff, and request-queue work waiting at a stage, to the agents of a pool. It picks the least-loaded available agent who speaks the conversation's language, and drops the language rule after `LanguageWait` (2 minutes). Agents set their availability, languages and cap. Every move is logged.
  - Set it up with `desk.New(desk.Config{Store, Hook, Support, Queue, QueueStore, Guide, Approver, LanguageWait, SweepEvery, Now})`, then `desk.Attach(ctx, panel, d)`. Attach registers the "Desk" screens, follows the support and queue events, and starts the sweep (on start and every `SweepEvery`, 3 minutes). Pass `d.GuideEvent` as the guide's `OnEvent`.
  - Web screens: **My work** (`desk-work`: Mine / Waiting, Take, hand_over, reassign, My status), **Team** (`desk-team`, for leads: edit_status, reassign_all), **Approvals** (`desk-approvals`: approve, reject, merge, quote, pass_on, pay, decline), **Developer** (`desk-developer`: accept, quote, done, reject, reopen, with Failed sends and retry), **Boundaries** and **Refusals**.
  - A pool with `TenantID: ""` covers its panel's or stage's work of every tenant (Waiting, Take, reassign).
  - The sweep also catches up on work the desk never heard of (a hand-off through another service, a lost event, a restart): live conversations and pending or developer items with nothing open are assigned, and a conversation sent to another panel moves to that pool.
  - The support ticket screen gets Assigned to, Assignment history, Walks, and the hand_over / reassign actions through `support.WithExtension(d.Extension())`.
  - Assignment never grants rights: queue actions run with the user's own `Approver`, and a record the user may not open is not found.
  - `sqlstore.Store.Desk()` is the SQL desk store, and `pkg/desk/desktest` is the shared suite for custom stores.
  - `sqlstore.Store.Tickets()` now also keeps intakes (`AddIntake`, `ListIntakes`) and voice recordings (`AddRecording`, `GetRecording`).
  - New example: `go run ./examples/desk`. See "Agent desk" in `DOCUMENTATION.md`.
  - Web panels only; Flutter panels follow in slice 5b.
- **Resource tabs on the web panel**: a resource's `Tabs(...)` (or `EnableTabs`) now shows as a tab bar above the web list. Links set `?tab=<key>` and keep search, sort and filters; the active tab (the first by default) is marked, its `TabBadge` shown, and its `Query` reaches `OnList` as filters, the same as from the client API.
- **`BaseResource.ExtendTable` and `BaseResource.ExtendInfolist`**, with **`Table.AppendActions`** and **`Infolist.Append`**: add row actions and view entries to a resource built elsewhere instead of replacing its table or infolist.
- **`support.WithExtension(fn)`**: an option of `support.NewSupportResource` that changes the finished resource (with `ExtendTable` / `ExtendInfolist`). The agent desk uses it: `support.WithExtension(d.Extension())` adds "Assigned to", the assignment history, the AI's walks and the Hand over / Reassign actions to the support ticket screen.
- **`infolists.AudioEntry` and `tables.AudioColumn`**: play a recording (URL or `data:` URI, with its MIME type from `Source`) on the view page or in a list cell. The support resource's view page plays voice recordings with `AudioEntry`.
- **`infolists.TimelineEntry`**: a record's events (`infolists.TimelineItem`: time, title, body, color) as a vertical timeline, newest first, with "Nothing yet" when there are none.
- **`Table.Poll(interval)`**: a list refreshes itself every interval. The web list swaps only the table and keeps its tab, search, sort, filters and page; the client API list answer (and table meta) carries `"poll"`.
- **`filament.ActionNotice(message)`** (`*filament.ActionNoticeError`): an action's `Handle` returns it when it ran and has a message for this run (e.g. "Moved 3 of 4; 1 couldn't move."). The web panel goes back to the list and shows it once as an info notice; the client API answers `200` with it as the `"message"`, in place of the `SuccessMessage`.
- **`filament.ActionConflict(message)`** (`*filament.ActionConflictError`): an action that lost a race returns it; the web panel goes back to the list and shows the message once as a notice (`303`), the client API answers `409` with `{"message": ...}`.
- **`support.WithService(svc)`**: the support resource's row actions (Escalate to Live, Escalate to Super Admin, Resolve) run on `svc`, the service your app (and the agent desk) listens to. Without it they use the default service when it keeps the resource's store.
- **`forms.TextareaField.HelperText`**: textareas now show their helper text.
- **`support.WithProvider` and `support.WithSpeechProcessor`**: options of `support.NewSupportResource` that set the AI provider and the speech processor of the support chat. They are set on the default service, which the panel's chat routes use, and on the resource's own service.
- `pkg/support` re-exports `Provider` (GoLaravel's `ai.Provider`), `NewHTTPSpeechProcessor`, `HTTPSpeechConfig`, `HTTPSpeechProcessor`, `NewDefaultSpeechProcessor`, `ErrorEvent`, `ErrVoiceNotConfigured` and `ErrEmptyTranscript`.

### Changed
- Requires GoLaravel v1.43.0.
- **Web lists of resources with `Tabs` or `EnableTabs` now show the tab bar**, and the active tab's `Query` reaches `OnList` as filters (before, only the Flutter client applied it). A resource with `EnableTabs` (its own or the panel's) gets the default All / Active / Inactive tabs, whose `status=active|inactive` filter now applies on the web too; for example, on a panel with `EnableTabs` the support resource's "Active" tab filters by a status no ticket has. Give such resources their own `Tabs(...)` or check the `status` filter in `OnList`.
- **The support resource's Escalate to Live, Escalate to Super Admin and Resolve buttons now run.** They used the legacy `TableAction.Action` handler, which no route runs, so they did nothing; they are now `Handle` actions on the service from `support.WithService` (see Added), reachable from the web list and the client API by anyone who may open the ticket. Escalate to Super Admin shows only on an open ticket that is not already with the super admin panel, so it no longer reopens resolved or closed tickets.
- `sqlstore`'s ticket store wraps GoLaravel's `support.ErrTicketNotFound` for an unknown ticket, and indexes `support_intakes(created_at)`.
- **The support chat now needs an AI provider and a speech processor.** GoLaravel v1.39.0 replaced the keyword replies and sample voice transcriptions with a real AI chat, and neither has a default. **If you use the support chat, set both:**
  ```go
  claude, _ := anthropic.New(anthropic.Config{APIKey: os.Getenv("ANTHROPIC_API_KEY")})
  speech, _ := support.NewHTTPSpeechProcessor(support.HTTPSpeechConfig{
      URL: "https://api.openai.com/v1/audio/transcriptions", APIKey: os.Getenv("OPENAI_API_KEY"), Model: "whisper-1",
  })
  panel.Resource(support.NewSupportResource(
      support.WithProvider(claude),
      support.WithSpeechProcessor(speech),
  ))
  ```
  - Without a provider, every message is handed to a person: the ticket goes to live mode and the user gets a system notice.
  - Without a speech processor, a voice request fails with an error that wraps `support.ErrVoiceNotConfigured`, and `POST /api/support/voice-feature` answers `500`.
  - The assistant hands off, records bugs and records feature requests by calling tools, not by keywords in the message. Tests that expected the old canned replies need `ai.NewFake` and a stub speech processor.
  - See "AI Provider & Speech Processor" in `DOCUMENTATION.md`, and GoLaravel's changelog for the other behaviour changes in its `pkg/support`.

---

## [v1.87.0] - 2026-12-14

### Added
- **Web theme: the brand's style tokens.** The web panel now applies `Brand.BackgroundColor`, `SurfaceColor`, `TextColor` and their `Dark*` variants, `Radius` (0 to 32 px), `ButtonShape` (pill, rounded, square), `Density: compact`, `HeadingFont` (with `HeadingFontURL` as an `@font-face`) and a forced `ThemeMode`, as the Flutter client does. Colours must be hex; anything else is ignored. `Style` presets are still Flutter-only.
- **Report date ranges: a Quick range select** (`reports.Filters.DateRange`), the same as resource-list date filters.
- **Web lists: a chip per advanced-search rule**, removable one by one.

### Fixed
- **Web lists now apply `advanced_search` from the URL.** A saved view or shared link with an advanced search used to open as an unfiltered list on the web (the API and exports already honoured it). The filter form also keeps it when another filter changes.

---

## [v1.86.0] - 2026-12-14

### Added
- **Web lists: live counts for refined filters.** The web list gets the same facet counts the API sends: each refined filter shows how many records each value would add, with the search and the other filters applied (not its own). A refined filter with no listed options offers the values found in the data; listed options with no match show 0; a chosen value that matches nothing stays tickable. `FacetCounts(fn)` is honoured; otherwise up to `MaxFacetScan` rows are read per refined filter on each page load.
- **Date range filters: a Quick range select** (Today, Last 7 / 30 days, This / Last month, This quarter, This year, Clear) that fills the from/to boxes and submits.
- **Tables: a Compact / Comfortable density toggle and draggable column edges** (double-click resets). Both are remembered in the browser and survive boosted navigation.

---

## [v1.85.0] - 2026-12-14

### Added
- **Resource lists: filter chips.** Each active filter shows as a removable chip under the filter bar (one per value of a multiple-choice filter, one per range), with Clear filters. Removing a chip keeps the other filters, search, sort, grouping and page size.
- **Refined filters: dropdown with search and Apply.** The open checkbox list is now a dropdown whose button reads All, the chosen label or N selected. Ticking no longer reloads the page; Apply submits and Clear unticks all. Lists of more than 8 options get a search box.

---

## [v1.84.0] - 2026-12-14

### Added
- **Web panel: boosted navigation.** After sign-in, clicks on same-panel links and GET/POST form submits fetch the next page in the background and swap only the page (sidebar, content, title, notifications) with `history.pushState`, so moving around no longer reloads the whole page. Back/forward, scroll reset, `#anchor` links and a thin progress bar are handled, and inline scripts and widgets on the new page run again. Anything unusual falls back to a normal page load: `target=_blank`, modifier-clicks, `download` links, `?export=`/`?download=`/`?print`, sign-in/sign-out and other auth pages, non-HTML or off-panel responses, errors, and elements inside `data-no-boost`. A POST that answers with a file is saved as a download, and `form.submit()` (auto-submitting filters) is boosted too. `Panel.DisableBoost()` turns it off. `examples/boost` is a small panel with a Playwright check (`check.mjs`).

### Fixed
- Notification stream (`initSSE`) and chart polling no longer pile up when a page's scripts run more than once.

---

## [v1.83.0] - 2026-12-14

### Added
- Reports: `Filters.DateRange` (from/to date boxes), `Filters.Multi` (checkbox dropdown with Apply) and `Filters.Chips` (a removable chip per active choice, plus Clear all). A `Select`'s first option counts as unfiltered and removing a chip resets to it; `Filters.Quiet` leaves a control out of the chips.

---

## [v1.82.0] - 2026-12-14

### Added
- Web panel: a built-in favicon (`<panel>/assets/favicon.svg`) when no `Favicon()` is set, `Panel.MetaDescription()` (description and og:description), `og:site_name`, and `Panel.Robots()` (default `noindex, nofollow`, since panels are sign-in gated) in every page head.
- Presentations: decks carry an icon in their brand colour, a canonical link, `og:url`, `og:image` (new `image` field), a Twitter card and a robots tag (`Options.Robots`; `noindex` by default while the index is off).

---

## [v1.81.0] - 2026-12-14

### Added
- **`pkg/presentations`: sales presentations from JSON.** A deck is one JSON file of slides of fixed types (title, statement, problem, before/after, stats, steps, features, screenshot, quote, pricing, call to action) and a theme; the engine draws it as one self-contained HTML page with keyboard, click, swipe and trackpad navigation, a progress bar, staged reveals, numbers that count up, a presenter view with notes and a timer (`P`), an overview (`O`), print-to-PDF (`?print`), reduced-motion support and a phone layout. `Load` reads a folder (or an embedded one) and fails with every problem at once: bad JSON with line and column, unknown fields, unknown slide types or icons, missing fields, unsafe links. `Mount` serves decks at `/p/<slug>` with their `assets/` pictures; `?ref=CODE` carries a referral code into the deck's buttons, and `Options.Brand` brands a deck per viewer. `Library.Links` lists every deck's address for an affiliate sales kit.
- **`cmd/present`** previews a folder of decks while you write them (`-check` validates them for CI).

---

## [v1.80.0] - 2026-12-12

### Added
- **`pkg/reports`: a kit for analytics pages.** Stat tiles with deltas and sparklines; bar, stacked-bar, line and mixed charts drawn on the server as SVG (no chart library to load, so they work offline and print as they look); waterfall, funnel, ranked bar list, segmented bar and meter; a timeline strip of lanes, spans and single-day marks; a GET filter row whose state lives in the address; report tables with whole-row links, tones and a totals row; badges, callouts, tabs and key-value lists. Every chart has a legend when it has two or more series, one tooltip that lists every series, keyboard focus, and a table view of the same numbers. The colours are a fixed categorical order checked for colour-blind separation in light and dark mode. Styles and the hover script ship in `filament.css` / `filament.js`, with a print stylesheet that drops the navigation.
- **`filament.NewPage`** builds a panel page of your own (a report, a tool, a settings screen) at `<panel>/<slug>`, shown inside the panel layout. `Content` sets the body; `Get` and `Post` add routes below it; `Group`, `Icon`, `Sort`, `HiddenFromNavigation`, `CanAccess`, `Permission` and `RequiresFeature` place and guard it. Every route runs the panel's access checks first, and `Post` routes check the CSRF token.
- **`Panel.RenderPage`** writes any HTML inside the panel layout, and **`Panel.CSRFField`** returns the hidden token input for a form.
- **Report tables download.** `Table.XLSX(sheet)` and `Table.CSV()` give the table as a spreadsheet, with markup stripped and figures written as numbers; `Table.Records()` returns the same headers and rows.
- **`pkg/xlsx`**: `xlsx.Build(sheet, headers, rows)` writes a one-sheet workbook with no dependency. The resource exporter now uses it.
- **`filament.ErrResponded`**: a page's `Content` returns it after writing its own response, such as a file download, so the page isn't rendered over it.
- **`reports.Col.Wrap`** lets one column of a compact table run onto more lines (notes, descriptions) while the rest stay on one line.
- **`reports.Series.Step` and `reports.Part.Step`** colour a series from a five-step ramp of one hue, for ordered categories such as age bands.
- Styles for a settings form of labelled choices (`.rp-rules`, `.rp-rule`).

### Changed
- `artisan make:filament-page` now generates a `filament.NewPage`. The page it generated before used `filament.NewContext`, which doesn't sign anyone in, so that page was open to visitors who weren't signed in. **If you have pages made by the old generator, call `panel.AuthorizeAccess(c)` in their routes or move them to `filament.NewPage`.**
- The top bar shows the signed-in user's name when the user model has one, and falls back to the identifier.
- Requires GoLaravel v1.38.0.

### Fixed
- A sidebar link is now marked active only on its own address and the ones below it. `/admin/revenue` used to light up on `/admin/revenue-bridge` too.

---

## [v1.79.0] - 2026-12-11

### Added
- **`Panel.RegistrationUsing`** turns sign-up on and decides per request whether it is open, such as from a tenant setting. When it is closed, the sign-up page, form and API answer 404, and the login screen and the app's boot features (`auth.registration`, `auth.accounts.registration`) don't offer it. Signing in is unaffected.

---

## [v1.78.0] - 2026-12-11

### Added
- **`Panel.URLUsing`** picks the origin for email links (password reset, verification, sign-in links) per request, for a panel served on several hosts, such as one per shop. It returns an origin, or "" for the `URL` / `APP_URL` default. Values that aren't absolute http(s) URLs are ignored.

---

## [v1.77.0] - 2026-12-11

### Added
- **Dark-mode brand colours.** `Brand.DarkBackgroundColor`, `DarkSurfaceColor` and `DarkTextColor` set the page, card and text colours in dark mode, so a panel can match its site's dark mode too.
- **Heading font file.** `Brand.HeadingFontURL` names a TrueType or OpenType file that the Flutter client loads as `HeadingFont`. Web apps can't use the device's own fonts.

---

## [v1.76.0] - 2026-12-11

### Added
- **Sign-in codes.** With `Accounts.Codes` (a golaravel `verify.Broker`), `FindByContact` and `SignInUser`, people can sign in with a one-time code sent by email, SMS or WhatsApp. The API endpoints are `/api/login/code` and `/login/code/verify`. On the web there are `/login/code` pages and an emailed link that asks before signing in. `CreateFromContact` turns on sign-up by code. Unknown addresses get the same reply as known ones, and a code that proves an email address marks it verified.
- **Social sign-in.** `Accounts.Social` and `SocialUser` add "Continue with …" buttons: a browser flow at `<panel>/auth/<name>`, and ID tokens from native apps at `POST /api/login/social`. A `*PublicError` from `SocialUser` explains a refusal to the person.
- **Verification codes and policy.** With an email sender on `Codes`, verification emails carry a code, entered at `POST /api/email/verify` or on the web verify page. `Accounts.Verification` is `VerifyRequired` (default), `VerifySoft` (let the user in and show a banner) or `VerifyOff`.
- **Shared session.** `Panel.ShareSession("/")` lets a sibling site see the signed-in user with `Panel.UserFromRequest`. The Flutter web client signs the session cookie in and out (`/api/session`, same-origin only), and `Panel.LoginURL(returnTo)` links to sign-in.
- **return_to.** Web login, sign-in links and social sign-in go back to a local `return_to` path.
- **Theme tokens and storefront layout.** `Brand` gained `Style`, `Radius`, `BackgroundColor`, `SurfaceColor`, `TextColor`, `HeadingFont`, `ButtonShape` and `Density`, and the Flutter theme uses them. `Panel.Layout(filament.LayoutStorefront)` with `StorefrontUsing` draws the panel like a shop: header links, search, cart badge, tabs or bottom navigation, and a footer.
- **Flutter.** A code sign-in screen, social buttons, code entry on the verify screen, a soft-verification banner, the session hand-over on web, return_to, `AdminBrandStyle` and `StorefrontLayout`.

### Changed
- golaravel v1.37.0.
- A wrong verification code on a signed-in endpoint answers 422, not 401, so clients don't treat it as a lost session.

## [v1.75.0] - 2026-12-10

### Changed
- **Deleting a record deletes its files.** Deleting a record for good deletes its file fields' files, with their image sizes. This covers single, bulk, API and force deletes and relation managers. Soft deletes, failed deletes, links and `KeepReplacedFiles()` fields keep theirs.

## [v1.74.0] - 2026-12-10

### Added
- Requires golaravel v1.35.0.
- **Image sizes on upload fields:** `forms.FileUpload/ImageUpload(...).Sizes(imaging.DefaultSizes)` saves each image in smaller WebP sizes beside the original. The sizes are made at upload, moved with the image on save, and deleted when the image is replaced or removed.
  - With sizes set, files must really be images (or an allowed SVG) and are stored under their real format's extension.
  - `filament.ImageURL(disk, value, size)`, `tables.StorageImageURL` and `tables.ImageColumn(...).ImageSize("thumb")` give a size's URL.
  - Record `files` carry a `thumb` link, which the Flutter client uses for previews.
- **`DirectoryUsing(fn)`** on file fields: the folder of saved files chosen per request (a tenant's own folder).
- **`AllowURL()`** on file fields: users may paste an `http(s)` link instead of uploading. The Flutter client offers a "Paste link" button, and the server accepts only well-formed web links.

## [v1.73.0] - 2026-12-10

### Fixed
- Web forms: a repeater's or builder's row errors from the server (`items.0.name`) now show under that row's field, and the row is outlined in red. Before, only the message at the top of the form said something was wrong. The list's own error ("add at least one") shows under the list, and a required list (`Required()` or `MinItems(1+)`) gets a red `*` like other fields. The Flutter app already did this.

## [v1.72.0] - 2026-12-10

### Added
- **`BaseRelationManager.RequiresFeature(cond)`**: a relation tab shown only while a feature condition holds for the request's tenant, as resources, pages, widgets, columns and fields already can. While it does not, the tab is left out of the schema, the record's relations and the web edit page, and every request to it answers 404. ([docs](./DOCUMENTATION.md#conditions))

## [v1.71.0] - 2026-12-08

### Added
- **`Resource.ContentGrid(minCardWidth)`**: list a resource as a grid of cards on every screen size (picture from the first image column on top, title, two more columns, row actions). Schema JSON `content_grid`; Flutter grid view (two cards per row on phones).

## [v1.70.0] - 2026-12-08

### Added
- **AI refusal reasons**: when an AI app is refused a tool, it is told which switch refused it and who can change it: the area unticked for the connection, the area switched off in the workspace, AI switched off for the user's role, or AI read / AI change off for that permission on the role. When the user's normal permission refuses it, the default "you do not have permission" message stays. ([docs](./DOCUMENTATION.md#ai-permissions))

### Changed
- Requires golaravel v1.34.0 (`mcp.Options.Refusal`).

## [v1.69.0] - 2026-12-08

### Added
- **`forms.Builder`**: a list of typed blocks (`forms.Block(name).Label().Icon().MaxItems().Schema(...)`), stored as rows with the block name under `"type"`. Validated per block (with per-block limits), unknown blocks kept on save, uploads and nested lists inside blocks, server-rendered HTML, schema JSON (`type: "builder"`, `blocks`) and the Flutter editor (Add menu, labels and icons, reorder, duplicate, collapse). Generated Dart clients type Builder rows as maps. ([docs](./DOCUMENTATION.md#builder-typed-blocks))
- The Flutter repeater editor edits lists inside repeater rows, and shows a repeater's `AddActionLabel`.

## [v1.68.0] - 2026-12-07

### Added
- **AI permissions** for `Panel.MCP` ([docs](./DOCUMENTATION.md#ai-permissions), [plan](./docs/plans/ai-permissions.md)):
  - `RoleDef.AI` (`AIAccess{Off, ReadOff, ChangeOn}`): AI read on by default where the role can read, AI change off by default (owners and `*` roles included), "No AI". `Panel.AIAllowed`, `Panel.AIEnabled`; `AIPermissionUser` for apps with their own users.
  - Areas (menu groups and `mcp.Tool.Group`): a workspace setting per area on panels with `Features`; areas per connection on the consent page, the *AI apps* page and `PUT <panel>/api/mcp/connections/{id}`; personal tokens choose areas.
  - Role screens (web and Flutter) get an *AI apps* section; the roles API returns `ai` and `ai_rows`.
  - `MCPHidden(fields...)` and `MCPPermission(...)` resource options; `search` returns only what the AI may read; delegated client tools use the grant role's AI access in the client workspace.
  - Translations of the new Flutter strings (ar, de, es, fr).

### Changed
- **AI change is off by default.** Write tools are hidden until a role switches AI change on for their permission (or `MCPOptions.AllowAIChanges` on panels without permissions).
- A tool that changes data must name its permission (`Tool.Ability`); `Panel.MCP` panics otherwise.
- Resource tools now carry the permission `<slug>.viewAny` and their menu group as area. Needs golaravel v1.33.0.

## [v1.67.0] - 2026-12-07

### Added
- **Short connector URL:** `MCPOptions.Alias` (e.g. `"/mcp"`) and `MountMCPAlias(router, path, pick)`, which serves the alias for the panel `pick` chooses per host (platform on the base domain, workspace on a workspace host): the MCP server, its protected resource metadata and the authorization server metadata at the host root. Tokens work at the panel's `/mcp` path and at the alias. Needs golaravel v1.32.0.

## [v1.66.0] - 2026-12-07

### Added
- **AI apps pages** for `Panel.MCP` ([docs](./DOCUMENTATION.md#ai-apps-pages)):
  - Web panels: `<panel>/ai-apps` (in the user menu) with the connector URL and steps per AI app, AI requests to approve or reject, connected apps to disconnect, and personal tokens shown once.
  - Flutter admin: *AI apps* in the account hub (`AiAppsScreen`) with the same, from the schema's new `ai_connector` entry and the `<panel>/api/mcp` API. Translations in ar, de, es and fr.
- **`MCPDelegate`**: a partner panel's connector gets `clients_list` and the workspace panel's tools as `client_<tool>` with a `workspace` argument. Each call runs as the delegate in that workspace with the grant's role, tenant, `RefusePaths` and the workspace's `Enabled`, and is audited in both panels.

## [v1.65.0] - 2026-12-07

### Added
- **AI connector per panel (`Panel.MCP`)**, on golaravel's `pkg/mcp` and `pkg/mcp/oauth` ([docs](./DOCUMENTATION.md#18-ai-connector-panelmcp)):
  - Mounts `<panel>/mcp`, the OAuth sign-in at `<panel>/oauth/...` and discovery. The panel's middleware covers them on Flutter panels too.
  - Connecting uses the panel's own sign-in: a web session, else `AuthValidator` with two-factor (authenticator or recovery code) and login throttling, with the panel's brand.
  - Every call rebuilds the panel Context for the token's user and tenant and checks panel access, roles, `CanAccess` and the tenant again, so changes apply on the next call. `MCPContext(ctx)` gives it to tools.
  - Tool abilities use the panel's roles (or the user's `HasPermission`); `Enabled` gates the connector (e.g. a plan feature) at sign-in and on every call.
  - Built-in `me` and `search` tools; read-only `<slug>_list` / `<slug>_get` for resources marked `.MCP()`, limited to the table's columns (`MCPFields` adds more).
  - Rate limit per connection (60/minute, 1000/hour), an approval page for `ConfirmInPanel` tools, and a JSON API for connections, static tokens and AI requests (`<panel>/api/mcp`).
  - `activitylog.MCPAudit` logs every call as the user "via <app> (AI)"; record changes during AI calls are marked too.

## [v1.62.0] - 2026-12-01

### Added
- **Delegated access for apps with their own users:**
  - `DelegatedAccess.User` gives the delegate the app's own user (a `ShieldUser` scoped to the role). `Panel.Roles` is then not needed.
  - `DelegatedAccess.RefusePaths` lists more pages a delegate may never open.
  - The delegation's tenant is enforced when the app resolves tenants itself: a delegate is refused wherever `ctx.Tenant()` is another tenant.
- **Delegated sessions in the Flutter admin:**
  - On Flutter panels, `<panel>/delegate?token=…` hands the token to the app (`<panel>/?delegation=…`). The app asks the delegate to confirm whose account it opens and the access it gives.
  - The app then sends `X-Delegation-Token` on every request and keeps the session across reloads.
  - A banner shows who acts, for whom, the role and until when, with *End session*. `DelegationBanner` is exported for full-screen pages, and the account menu's *Sign out* becomes *End session*.
  - Server side: `/api/me` includes `delegation`, and `POST /api/delegation/end` calls `OnEnd` and returns `return_url`.
  - Translations of the new strings (ar, de, es, fr).

### Fixed
- Delegation routes are mounted on Flutter-engine panels and on panels without a login page. Before, `/delegate` answered 404 there.
- CORS allows the `X-Delegation-Token` header.
- Uploads and imports from the Flutter admin send `X-Tenant-ID` too.

## [v1.61.0] - 2026-12-01

### Added
- **Header actions on list pages:**
  - Table header actions with `Handle` run on the list, e.g. "Generate all barcodes".
  - They support confirmation, a form, `Authorize`, a success message and gates.
  - API: `POST /api/resources/{slug}/actions/{name}` runs one, and `.../form` returns its form. The resource meta lists only the ones the user may run.
  - Web: a confirmation or form page, run by a CSRF-protected POST.
  - Flutter: list toolbar buttons that reload the list.
- **`DefaultUsing` on every field type:**
  - Typed `DefaultUsing` (and `Default` where it was missing) on Select, Toggle, DatePicker / DateTimePicker, TimePicker, Textarea, Radio, CheckboxList, TagsInput, ColorPicker, Hidden and Custom. Number fields are `TextInput(...).Numeric()` and already had it.
  - The web form now uses `DefaultUsing` too; before, only the API did.
- **Export limits** (`Panel.ExportThrottle`): by default each user may start 10 server-side exports a minute, with 2 running at a time. Over the limit, an export gets `429` with `Retry-After`.

### Changed
- Ran gofmt over the files that were still unformatted (formatting only).

## [v1.60.0] - 2026-12-01

### Added
- **Share widget** (`widgets.NewShareWidget`): links to pass on, each with *Copy link*, *Share* and a QR code to scan.
  - Share opens the system share sheet: the Web Share API on the web, and the swappable `shareLink` hook in the Flutter admin (for example share_plus). Without a share sheet, it copies the message and link.
  - The server draws the QR code with golaravel `pkg/qrcode`: inline SVG on the web, while the Flutter admin paints it (`QrCodeView`). Tap the code for a large one.
- **`TableAction.RefreshOnReturn()`** for link actions whose flow finishes elsewhere, such as gateway onboarding:
  - web: the link opens in a new tab, and the page reloads when it gets focus again;
  - Flutter: the list or relation reloads once the app is back in the foreground (`whenAppResumes`).
- Translations of the new UI strings (ar, de, es, fr).

### Changed
- Requires golaravel v1.27.0.

## [v1.59.0] - 2026-12-01

### Changed
- **The web engine uses the per-request brand** (`Panel.BrandUsing`), as the Flutter client already did. This covers page titles, the sidebar (the logo when there is one), the login, account and roles pages, global search, a favicon link, and the theme CSS (brand primary and accent colours, and font).
- **Brand values are escaped** in HTML and CSS, so they can come from tenants or partners (white-label).

### Added
- `Panel.BrandFor(ctx)`: the brand resolved once per request.

## [v1.58.0] - 2026-12-01

### Added
- **Delegated access** (`Panel.DelegatedAccess`): someone from outside the panel, such as a partner's user, works in one tenant with one role until the access ends (GDAP-style).
  - **How the app grants it:** it signs tokens, and the panel verifies one on every request, so revoking or expiring the access ends the session at once.
  - **Starting a session:** web sessions start at `<panel>/delegate?token=…`, with *End session* at `/delegate-leave`. API and Flutter requests send `X-Delegation-Token`.
  - **What the delegate can do:** the tenant is fixed. Permissions are exactly the role's, never role management, impersonation or account pages.
  - **What others see:** a banner shows who is acting and for whom. The audit log records the delegate as the causer (type `Delegate`), with the grant, organisation and role.
  - **For your code:** `filament.DelegationOf(ctx)`, `filament.DelegatedUser`, `Panel.DelegateURL`.

## [v1.57.0] - 2026-11-30

### Changed
- **Updated golaravel to v1.26.1, which applies migrations without the `atlas` binary.**
  - `artisan migrate` and `artisan migrate:status` run natively on PostgreSQL and SQLite, and `artisan migrate:baseline <version>` is new.
  - Apps can call `database.Migrate`, `database.MigrationStatus` and `database.Baseline` from their own binaries with embedded migrations.
  - The runner is built on Atlas's own `migrate.Executor` and keeps history in Atlas's revision table, so it agrees with `atlas migrate apply`.
  - See *Migrations* in golaravel's `docs/migrations-and-seeding.md`.

## [v1.56.1] - 2026-11-30

### Fixed
- **Full-width dashboard widgets were squeezed into one column in the web panel.** `filament.css` had no `md:col-span-3` rule. A new test checks that every responsive grid class the Go code emits has a CSS rule.

## [v1.56.0] - 2026-11-30

### Added
- **Relation header actions.** `rm.HeaderActions(filament.NewRelationAction("generate")...Handle(fn))` adds buttons beside *Add* in a relation tab that run on the parent record (e.g. *Generate barcodes* on a product). Optional confirmation (`RequiresConfirmation`, `ModalHeading`, `ModalDescription`), `Authorize` per parent, and the handler's message is shown. Listed only for users who may edit the parent; runs at `POST …/{id}/relations/{relation}/actions/{action}`.
- **Edit after create.** `res.EditAfterCreate()`: after *Create* the form stays open as the new record's edit form, with its relation tabs, so related rows (variants, lines) can be added straight away. The resource meta carries `after_create: "edit"`; the create response's `id` is used. Closing still reloads the list.
- **`DefaultUsing(func(ctx) any)`** on fields (and `TextInput`): a default computed per request, e.g. the next free code, or one that depends on the parent record in a relation form (`filament.RelationParentID(ctx)`).
- `entdriver.Bind` reports the new record's id on create (`SetCreatedID`), so the create response, the audit log and `EditAfterCreate` have it.

### Fixed
- **Server validation errors are shown on the fields.** A 422 `errors` map now turns the matching inputs red with the message under them (also inside repeater rows, as `lines.0.sku`, whose row gets a red border), the banner names each field ("Lines, row 1: SKU: …"), the form scrolls to the first one, and an error clears as its field is edited. Before, only the first message was shown at the top of the form.
- **Required marks:** a repeater with `MinItems` and required toggles now show `*` like other required fields.

## [v1.55.0] - 2026-11-30

### Added
- **Payout screens** (golaravel v1.25). `payments.Register` adds three resources for paying money out through Stripe Connect, PayPal Payouts or manual transfers:
  - **Payout Accounts:** statuses and what the gateway still needs, a per-driver form (bank details are encrypted and masked), a copyable onboarding link, Sync, Disable and Enable.
  - **Payouts:**
    - send a payout (with an idempotency key, recording the approver);
    - Mark paid, failed or returned for manual transfers;
    - Retry, Sync and Cancel;
    - a history tab, and a badge for failed payouts.
  - **Payout Batches:** review your app's draft batches, then Approve and send or Cancel.
  - Every screen works per tenant like the payment screens, and is read-only on an `AllTenants()` support view.
- The go-live checklist's *Skip a check* offers the new *Sandbox payout* item.

### Fixed
- **Badge columns in web tables showed the raw value** (`pending_onboarding`) instead of their `Labels` (*Onboarding*). Only the Flutter app used the labels before.

### Changed
- Updated golaravel to v1.25.2:
  - payouts;
  - unsent payouts of a draft batch can't be settled by hand;
  - finishing payout onboarding from a copied link shows a page instead of a 404.

## [v1.54.0] - 2026-11-30

### Added
- **Plans in tenant settings** (golaravel v1.24.0). With a features manager that has plans (`features.Options{Plans}`):
  - a value set by the tenant's plan shows a **Plan: <key>** badge;
  - an override of a plan value shows the plan's value and **Reset to plan**;
  - the settings API returns `source`, `plan`, `inherited` and `inherited_from`;
  - the Flutter settings screen shows the same badges, with translations.

### Changed
- Updated golaravel to v1.24.0, which also brings `pkg/ledger` (double-entry ledger) and `pkg/invoice` (invoices and credit notes) for the SaaS billing work.

## [v1.53.0] - 2026-11-30

### Added
- **Sandbox and live keys on Payment Gateways** (golaravel v1.23.0):
  - each driver has a *sandbox keys* and a *live keys* section, and the sandbox one shows where to get keys, test cards and how to receive webhooks locally;
  - a key in the wrong set is refused;
  - new gateways start in test mode.
- **Go-live actions:** *Go-live checklist*, *Switch to live* (refused until the checklist passes), *Skip a check* (records who and why), *Back to sandbox* and *Clear test data*. A **Test** navigation badge shows while any enabled gateway is in test mode.
- **Payments per tenant.** With a tenant-scoped payment manager:
  - the payment resources work in the panel's tenant, so each store or reseller sets up its own gateways, with generated keys;
  - `payments.Platform()` manages the platform's own gateways on a central panel;
  - `payments.AllTenants()` gives a read-only support view of every tenant, without money actions unless `payments.AllowMoneyActions()`.

### Changed
- Switching a gateway to live mode now needs golaravel's go-live checklist to pass, and live mode is refused outside production (`APP_ENV`) unless allowed. Gateways already live keep working.
- The gateway form uses `<driver>__test__<setting>` and `<driver>__live__<setting>` fields. `<driver>__<setting>` is still accepted from API clients.

## [v1.52.1] - 2026-11-29

### Fixed
- **A panel route whose handler returned an error answered 200 with an empty body.** Updated golaravel to v1.22.2. Such errors are now logged and answered with a 500 `{"error":"Internal Server Error"}`; the error text is not sent. `ErrAccessDenied`, returned after `AuthorizeAccess` has written its 401/403 or redirect, keeps that response and is logged at debug level only.

## [v1.52.0] - 2026-11-29

### Added
- **`AdminController.open(url)`** for app pages in the Flutter admin: opens a screen of the panel in place, as a global search result or a workflow-map task does (`<panel>/resources/<slug>[/<id>|/new]`, `?search=` and filters, `<panel>/pages/<id>`, `<panel>/maps/<id>`). Returns false when no admin shell is shown, so the page can fall back to `openLink`.

## [v1.51.0] - 2026-11-29

### Added
- **Link actions in relation tables.** A relation manager's table can now have `Action(...).URL(...)` row actions, for example *Print labels* on a product's barcodes. The relation list sends each row's URL in `row_meta.links`, respecting `Visible` and `Authorize`, and the Flutter admin shows a button for each one, also when the record is opened read-only.

### Fixed
- **Relation row actions can check the request.** `Authorize` callbacks on relation table actions now find the request with `filament.FromContext`, as they already could on resource lists.

## [v1.50.0] - 2026-11-29

### Added
- **`Table.TotalsOnly()`**: shows only the "All results" row (from the resource's `SummariesUsing`), with no "This page" row or group subtotals. Use it when rows overlap, so adding up the rows on screen would count something twice (for example, several pack sizes of one product sharing one stock). Sent to API clients as `totals_only` in the table meta; the HTML table and the Flutter admin both respect it.

### Fixed
- **Flutter admin: wide tables can be scrolled sideways.** The sideways scrollbar used to sit after the last row, out of sight on a long list, and a mouse wheel couldn't reach it, so row actions in the last column (such as a custom *Post* action) could not be reached. The table now scrolls sideways within the visible area, and the scrollbar is always shown at the bottom of the screen.
- **Flutter admin: relation tables** (the items of a record) show their sideways scrollbar all the time too.

## [v1.49.1] - 2026-11-29

### Fixed
- **Workflow maps: tile icons and labels are centred.** Short labels such as "Orders" used to sit at the left of their tile, because the tile's content shrank to its text. The icon now sits at the same height in every tile, with the label centred below it, so tiles in a row line up whether their labels take one line or two.
- **Workflow maps on tablets and narrow windows.** When the grid of blocks doesn't fit, the blocks now stack full width in reading order, with arrows still drawn. Before, the grid was cut off behind a horizontal scroll that was easy to miss, and narrow blocks stretched whole rows tall.
- **Workflow maps on phones:**
  - each task's icon lines up with its name instead of the middle of its "Then" chips;
  - wrapped chips line up under the first chip;
  - tasks are listed in the order they appear on the map (row by row), not the order they were declared.
- **Icons:** `document-minus`, `document-plus`, `document-check`, `document-arrow-down/up`, `receipt-refund`, `receipt-percent`, `arrow-uturn-left/right`, `arrow-down/up-tray`, `pencil-square`, `inbox-arrow-down`, `inbox-stack`, `building-library`, `building-office-2`, `check-badge` and `user-plus`. These used to fall back to a generic check icon.

## [v1.49.0] - 2026-11-28

### Added
- **Workflow maps**: an area of the app drawn as blocks of tasks joined by arrows (*Create invoices → Receive payments → Record deposits*), each task opening its screen. See *Workflow Maps* in DOCUMENTATION.md.
  - `Panel.WorkflowMap(filament.NewWorkflowMap(id)...)`, with blocks placed on a grid (`MapBlock(...).At(col, row).Span(cols, rows)`).
  - Resources place themselves with `res.OnMap(map, block)`, as they pick a navigation group: label, icon, `Opens(MapList | MapCreate)`, `LeadsTo(...)` (solid arrows), `Feeds(...)` (dashed), `Cell`, `Badge`, `Visible`. Pages and links join with `NewMapTask(...).Page(id) / .URL(u)`.
  - Each user gets only the tasks whose screens they may open. Arrows to hidden tasks and empty blocks are left out, and `MapCreate` falls back to the list without create permission.
  - `Panel.Register` rejects mistakes: unknown blocks or tasks, duplicate ids, tasks that open nothing.
  - `GET /api/maps/{id}`, and `workflow_maps` in `/api/schema` (left out of the generated schema snapshot).
  - Flutter admin: maps in the menu (`#/maps/<id>`), blocks with elbowed arrows on wide screens, hover and focus highlighting, lists with *Then* chips on phones, and optionally at the top of the dashboard. RTL, dark mode and screen-reader labels are supported.

## [v1.48.0] - 2026-11-28

### Added
- **File fields in relation-manager forms**:
  - an upload endpoint per relation, `POST <resource>/<id>/relations/<relationship>/uploads`;
  - the same save step as resource forms: pending uploads move into place, other values must already be on the record, and replaced files are deleted after the save;
  - `files` in the relation form payload;
  - image links in relation list `row_meta`.
  - The Flutter app uploads to the relation endpoint.
- **File fields inside repeater rows**, nested repeaters included:
  - saved the same way, with errors keyed by row (`tracks.1.cover`);
  - a row may keep any file the repeater held, so rows can be reordered;
  - files that are in no row any more are deleted after the save;
  - links come in `files` as `<repeater>.<field>`.
  - The Flutter repeater editor uses the full file field editor in each row.
- **Pictures in phone cards**: list and relation cards on narrow screens show the first image column as a picture beside the title. They used to leave image columns out and take the title from the first column.
- **Demo:** product variants have a swatch image, a file field in a relation form.

### Changed
- **golaravel v1.22.1**, which fixes a routing bug the relation upload route ran into.

## [v1.47.0] - 2026-11-28

### Added
- **Filament-style file field options**:
  - `Visibility("private" | "public")`, `MinSize`, `MinFiles`, `StoreFileNamesIn` and `GetUploadedFileNameUsing`;
  - `Downloadable`, `Openable`, `Reorderable`, `AppendFiles` and `KeepReplacedFiles`;
  - `ImageResizeTargetWidth` / `ImageResizeTargetHeight`, `ImageResizeMode` and `ImageCropAspectRatio`.
  - The options are included in the form schema the Flutter app reads.
- **Image crop and resize on upload**, for PNG, JPEG and still GIFs. Images are never enlarged.
- **File links for clients**:
  - the record endpoint returns `files` (`value`, `url` and `name` per file field), with signed links on private disks;
  - list rows carry image column links in `row_meta[id].images`;
  - `ImageColumn.Disk(name)` and `tables.StorageURL`.
- **`filament.PruneTemporaryUploads(disk, olderThan)`**. Uploads also prune their disk hourly.
- **Flutter file fields rebuilt**:
  - **Uploading:** each file shows its upload progress and can be cancelled. Failed uploads can be retried, and saving waits until uploads finish or failures are dealt with.
  - **Limits:** size and file-count limits are checked before a file is sent.
  - **Images:** a thumbnail grid with a full-size preview that you can zoom. Avatar fields show a round picture.
  - **Stored files:** they show their real names, plus Download and Open buttons (`Downloadable` / `Openable`). Multiple-file fields can be reordered (`Reorderable`), and `AppendFiles` puts new files last.
  - **Adding files:** phones get a Camera button for image fields (`image_picker`), and desktop and web accept files dropped onto the field (`desktop_drop`).
  - **Cropping:** images are cropped to `ImageCropAspectRatio` before upload (`crop_your_image`). Avatars crop square.
  - **Links:** edit forms and image cells use the links the server sends, so files on private disks show through signed links.
  - **Setup:** iOS apps need `NSCameraUsageDescription` and `NSPhotoLibraryUsageDescription` in `Info.plist` for the camera.
- **The edit form payload includes `files`** with links to the stored files.

### Changed
- **Uploads are stored for good only when the record is saved.**
  - The upload endpoint stores picked files in `tmp-uploads/` on the field's disk and returns a `tmp:` value.
  - Saving through the API moves them into the field's `Directory`.
  - Values that weren't uploaded to that field, and aren't already on the record, are refused with 422.
  - When a save fails, the files go back to the temporary area.
  - Files removed from a field, or replaced, are deleted after the save. `KeepReplacedFiles()` keeps them.
  - Panels using `UploadsUsing` are not affected.
  - The HTML panel's forms don't use this yet.
- **The upload endpoint allows files up to 64 MB**, regardless of the app-wide body limit (it uses `middleware.MaxBodySize`).
- **golaravel v1.22.0** (from v1.21.0), for uploads, file serving and storage fakes.
- **The demo and the example app call `app.ServeStorage()`.**
- **Demo uploads.**
  - Products have photo galleries, shrunk to 1200px wide; the first eight have sample photos.
  - Customers have round avatars, cropped square.
  - Products have private PDF spec sheets, shown through signed links.
  - Files are kept in a temporary folder that is wiped at every hourly reset. The sandbox still caps requests at 1 MB.

## [v1.46.2] - 2026-11-27

### Changed
- **golaravel v1.21.0** (from v1.19.0). Nothing changes in gofilament; the new golaravel releases add Flutter offline sync, the features endpoint with TypeScript and Flutter feature clients, offline sync tests on MySQL and Postgres, and `artisan make:syncable`.

## [v1.46.1] - 2026-11-27

### Security
- **`Context.Tenant()` fails closed.** It used to fall back to the raw `:tenant` path segment (and to a tenant left in the request context) when the panel had refused that tenant, because no `TenantLoader` entry matched or `CanAccessTenant` said no. Code trusting it could then act on another tenant: `/admin/initech/...` worked for a user outside `initech`. It now returns only the tenant the panel resolved and checked (or `CurrentTenant` / `SetTenant` set); a refused or unknown tenant gives `""`, and the request context's `privacy` tenant is cleared too, so ORM queries scoped by it fail closed as well. On a panel without `Tenancy`, the tenant set by middleware (`privacy.WithTenantID`) is still used as before.
- New `Context.RequestedTenant()` returns the raw, unchecked key (path, cookie, header, subdomain or middleware) for display or redirects only.
- **Roles**: a binding in one tenant gives no power to grant or revoke roles there unless the panel lets the user use that tenant, so a leftover binding in a tenant the user has left can't be used to hand out roles in it. Bindings for every tenant (`*`) are unaffected.
- **Support tickets**: on a tenant-scoped panel (`TenantAdminSupport`, `TenantScoping`), staff with no allowed tenant now see no tickets instead of every tenant's, cannot pick another tenant with `?tenant_id=` (super admin panels still can), and the support resource answers 404 for another tenant's ticket opened by ID.
- Upgrade note: on a panel with `Tenancy`, a tenant that only middleware put in the request context is now a candidate like a cookie, and needs a `TenantLoader`, `CanAccessTenant` or `CurrentTenant` to accept it.

## [v1.46.0] - 2026-11-27

### Added
- **Per-tenant features and settings** on GoLaravel's `pkg/features`. `Panel.Features(mgr)` adds a tenant settings page (`<panel>/tenant-settings`) and its API (`<panel>/api/tenant-settings`), built from `mgr.Definitions()` and grouped by `Group`: a toggle for `bool`, a select for `enum`, a number input with min/max for `int`, a text input for `string` and a JSON editor for `json`. Each field shows Overridden or Default and has Reset to default, and invalid values show their error on the field. Only `TenantAdmin` features are listed; the endpoints refuse `SuperAdmin` ones with 403, so a tenant can't enable a paid feature by posting its key. `TenantSettings(cfg)` sets the slug, label and who may use it (`tenant-settings.manage` with Roles).
- **Central tenant features screen**: `Panel.TenantFeaturesAdmin(mgr, cfg)` lists tenants and edits any tenant's features, `SuperAdmin` ones included, through `features.ForTenant` (web and `<panel>/api/tenant-features/{tenant}`).
- **Feature gates**: `filament.FeatureEnabled`, `FeatureDisabled`, `FeatureIs`, `FeatureIn`, `AllOf` and `AnyOf` build a `filament.Condition`, and `RequiresFeature(cond)` gates resources, Flutter pages (and custom pages implementing `FeatureGated`), widgets, table row/header/bulk actions, table columns, and form fields, sections and grids. `NavigationItem.Feature` gates a custom item. A gated-out resource or page also answers 404 to every web and API URL under it; gated actions can't be run, gated columns aren't exported or editable, and gated form values are dropped by validation. Conditions fail closed: no tenant or a failed lookup hides the item.
- **One feature load per request**: panel requests carry a `features.WithMemo` request memo next to the tenant (`privacy.WithTenantID`).
- **Flutter admin**: `/api/schema` sends the tenant's `Public` features (`features`) and `tenant_settings`; the account hub opens a **Tenant settings** screen (`TenantSettingsScreen`) with the same controls, badges, reset and field errors. Feature-hidden resources, pages, widgets, columns and actions are left out of the schema.
- **Demo**: the shop can turn the Ship and Invoice order actions off under Tenant settings, and the Audit log is gated by a `SuperAdmin` feature.
- **Flutter central screen**: on a panel with `TenantFeaturesAdmin`, the account hub opens **Tenant features** (`TenantFeaturesAdminScreen`): pick a tenant (from `GET <panel>/api/tenant-features`, or by key), then edit its features with a *Super admin only* badge on platform-managed ones.
- **Gated form fields refuse their endpoints too**: option search, create-option forms and uploads look fields up with `forms.FindFieldFor` / `BaseResource.FormFieldFor(ctx, name)`, so a field hidden by a feature answers 404. `forms.FindField` without a request skips gated fields.
- **Tenant settings with `TenantPathScoping`**: the page is also served at `<panel>/<tenant>/tenant-settings`, where the navigation links. It only uses the tenant the panel resolved and checked, never an unchecked path segment.
- `tables.Table.WithContext`, `AllColumnNames` and `AllBulkActionNames`; `BaseResource.ColumnsFor`, `FiltersFor`, `DefaultColumnsFor`, `SelectableColumnsFor` and `BulkActionAllowed`.

### Changed
- **Requires GoLaravel v1.19.0**, the release that ships `pkg/features`.
- `BaseRelationManager.GetTable` builds a fresh table on each call instead of reusing one shared instance.

### Fixed
- Missing Arabic, German, Spanish and French translations for six account hub strings ("Workspace", "Signed in", ...), which failed `TestUITranslationsCoverTheFlutterApp`.

## [v1.45.0] - 2026-11-27

### Added
- **Flutter admin sized for phones, tablets and desktops**: one set of breakpoints (`AdminFormFactor`: phone under 600px, tablet under 1024px, desktop) and per-layout sizes (`AdminSizes`: top bar, control and search heights, icon buttons, padding, font sizes) carried by the theme. `buildAdminTheme` takes a `formFactor`, and the app rebuilds its theme when the window crosses a breakpoint. Inputs, buttons and icon buttons are no longer phone-tall on every screen.
- **Account hub**: the top bar avatar opens a page (on phones) or a dialog (tablets and desktops) with the signed-in user, Your account, Settings, Roles, the workspace (tenant), appearance, language and sign out (with a confirmation). Settings and Your account open the same way. `showAdaptivePage`, `showAdaptiveSheet` and `AdaptiveDialog` are exported.

### Changed
- **Flutter list toolbar**: secondary actions (group by, columns, views, export, import, reorder, refresh) show as icons while they fit and go under a ⋮ menu when they don't. On phones the search field fills the row next to ⋮, and New is a floating button. Range, refined and advanced-search filters open as bottom sheets on phones.
- **Flutter top bar** is 56px on phones and keeps only the menu, title, notifications, search and avatar; the tenant switcher is an icon on tablets, and the theme toggle shows on desktops (all are in the account hub).
- **Flutter forms on phones** respect the safe area and put Cancel / Save full width along the bottom.

## [v1.44.0] - 2026-11-26

### Added
- **Dashboard grid in the Flutter admin**: widgets are laid out three columns wide (two on tablets, one on phones) by their span, as in the web panel, instead of one per row. `Span(n)`, `Order(n)`, `Visible(fn)` and `Key(id)` are on every widget.
- **Stat changes and trend lines**: `Stat.Change(percent, caption)` / `ChangeBetween(current, previous, caption)` show "+12.5% vs last week" with an arrow. The colour follows `LowerIsBetter()`. `ChartValues([]float64)` draws a trend line from amounts. The Flutter admin now shows the trend line, and a stat with a `URL` opens it.
- **Chart formats and mixed series**: `ChartWidget.Money(currency)` / `ValueFormat(FormatMoney | FormatPercent | FormatNumber)` format the axis and tooltips, `FilterOrder(...)` orders the period buttons, and a dataset's `Type: "bar"` or `"line"` mixes bars and a line on one chart. The chart's `Description` is sent to clients. In the Flutter admin, hovering or tapping a chart shows the values at that point (a slice's value and share on pie and doughnut charts).
- **Table widget**: column `Format` (number, money, percent) and `Align`, `Description`, `EmptyText`, and rows that open a link (`widgets.RowURL`). An empty table is sent as `[]`.
- **Flutter admin draws every dashboard widget type**: tables, breakdowns, progress meters, quick actions and banners, as well as stats and charts. `DashboardCard`, `dashboardColor` and `formatWidgetValue` are exported for custom widgets.
- **Links with filters**: panel URLs opened by the Flutter admin (dashboard links, notifications, global search) carry `filter_<name>=` / `filters[<name>]=` and `search=` to the resource list.
- **Demo dashboard** uses the grid, the stat changes, money formatting and order links.

## [v1.43.1] - 2026-11-25

### Fixed
- **Read-only relations answered success to writes**: a relation manager without `OnCreate`, `OnUpdate` or `OnDelete` replied 201 / 200 ("created successfully") to create, update and delete requests while doing nothing. Those requests now answer 405 (`ErrRelationCreateUnavailable`, `ErrRelationUpdateUnavailable`, `ErrRelationDeleteUnavailable`), on the API and the web routes. The relation's abilities already reported these operations as unavailable, so clients that follow them are unaffected. Web relation routes also answer with the error's own status (`StatusCode()`) instead of always 500.

## [v1.43.0] - 2026-11-24

### Added
- **Payment gateway admin (`pkg/payments`)**: `payments.Register(panel, mgr)` adds four resources on top of golaravel's `pkg/payment`. **Payment Gateways** lets you configure Stripe, PayPal, PayHere, OnePay, Tabby, Tamara, the test gateway or any driver plugin: the form shows only the chosen driver's settings, secrets are write-only and encrypted, and each gateway has its webhook URL and a connection test. **Payments** has filters, search, a read-only record view with a History tab, and Refund, Capture, Void and Sync actions where the gateway supports them. **Subscriptions** shows the schedule, periods paid and next billing date, with Payments and History tabs and Retry, Sync and Cancel actions. **Saved Payment Methods** lists saved cards, with Revoke. 
- **Conditional form components (`VisibleWhen`)**: `Section`, `Grid` and fields can be shown only while another field holds given values. The web panel and the Flutter admin evaluate it as the user edits, and `forms.Validate` drops hidden values and skips their rules. It's described as `visible_when` in the form JSON.

### Changed
- **golaravel v1.18.0** (payment gateways, saved cards and subscriptions).

## [v1.42.0] - 2026-11-24

### Added
- **Create a missing option from a select**: `forms.Select(...).CreateOptionFrom("categories")` (reusing that resource's form, validation, create handler and create permission), or `CreateOptionForm(...)` with `CreateOptionUsing(fn)`. The Flutter admin's picker offers **Create …** / **Create "typed text"**, opens a small form prefilled with the search text, then adds and selects the new option, keeping everything already typed in the form. The select's schema carries `create_option`, and the API adds `GET`/`POST /resources/{slug}/form/options/create?field=`. The resource create API now returns the new record's `id` when the handler reports it (`SetCreatedID` or `data["id"]`).
- **Demo**: a Categories resource. The product form's category is a select that can create a category on the spot, for admins only (warehouse staff don't get the entry).
- **Flutter: Settings screen** (account menu → Settings): appearance (System, Light or Dark), language (the panel's `Locales`) and the desktop sidebar mode, each shown when the panel offers it, plus a link to the account screen. Choices are remembered on the device and stay in sync with the top-bar controls. The screen is translated into Arabic, German, Spanish and French.
- **Demo: printable invoices**: each order has an **Invoice** action that opens a print-ready page. It is rendered on the server by GoLaravel + Templ in about 20 µs (shown on the page and in a `Server-Timing` header), behind a signed link that expires after an hour.
- **Demo**: its own icon (favicon, app icons and brand mark) instead of the Flutter default, and the app in English, Arabic (right to left), German, Spanish and French.
- **Live facet counts for refined filters**: list responses now include `facets` (`{column: {value: count}}`) for every `tables.RefinedFilter`. Each column's counts apply the search and the other filters but not its own, and the Flutter filter dialog shows them. A refined filter without `Options` offers the values found in the data, and listed options are sorted by label. Counts are read through `OnList`, up to `filament.MaxFacetScan` records; for large tables, `Resource.FacetCounts(fn)` counts in the database instead.
- **Collapsible desktop sidebar in the Flutter admin**: a top-bar button switches the sidebar between full width, an icon rail (labels as tooltips) and hidden, and each device remembers the choice. `Panel.SidebarCollapseModes(filament.SidebarIcons, filament.SidebarHidden)` picks which collapsed forms are offered (both by default), `Panel.SidebarDefaultMode(...)` sets the starting one, and `SidebarCollapsibleOnDesktop(false)` turns it off. The schema carries `sidebar: {collapsible, modes, default}`.
- **Demo**: refined filters on product brand and category, order status and channel, and customer country, plus the collapsible sidebar.
- **Live demo** (`demo/`, deployed to https://demo.gofilament.elridhma.com by `.github/workflows/demo.yml`): Apex Store, a shop back office in the Flutter admin app, served with its panel API from one Go binary. It has products with variant and barcode tabs, orders with an audit trail, customers, dashboard charts, admin and warehouse roles with one-click demo sign-in, and sample data that resets every hour. The website's landing page links to it, with a screenshot.
- **Flutter: several demo accounts**: `GoFilamentAdmin(demoLogins: [...])` shows one button per account, and `DemoLogin(submit: true)` signs in with a single tap.

### Fixed
- **Flutter: relation manager tables did not adapt to small screens**: they always drew a wide table that scrolled sideways. Below 600 px of their own width (a phone, or a narrow form dialog) they now show one card per record, like the resource list: the first column as the title, the others as labelled fields, with the edit and delete buttons.
- **Demo invoice prints**: the layout is now built from HTML tables (header, parties, line items with the totals in `<tfoot>`), with print styles. Colours are kept, the page is A4, column headings repeat on every page, and rows don't split across pages. Amounts show thousands separators.
- **Flutter: every menu item had the same icon when resources used `heroicon-<name>`** (or Heroicons v2 names such as `qr-code`): only `heroicon-o-<name>` was recognised. All spellings and about 60 more Heroicons v2 names now map to Material icons.
- **Refined filter options came in random order**: they were built from a Go map.
- **Dashboard charts without a `WidgetID` all showed the first chart's data**: they shared an empty id, so `/widgets/{id}/data` answered every chart with the same widget. `Panel.Widget` now gives widgets without an id their own (`widget-1`, `widget-2`, ...).

## [v1.41.0] - 2026-11-23

### Changed
- **Flutter: relations as tabs**: a record with more than one relation manager (for example a product's variants and barcodes) shows them as tabs under its form, one table at a time, instead of stacking every table. Each tab keeps its rows when you switch. A record with one relation looks as before.

### Fixed
- **Flutter: file fields link to files given as URLs**: a stored value that is already a URL or an absolute path (`http://`, `https://`, `/`) now opens as a link instead of showing only its name.

## [v1.40.1] - 2026-11-23

### Added
- **Project website** at https://gofilament.elridhma.com: a landing page, the documentation for every release (a version switcher, with `/docs/latest/` by default) and this changelog. It is rebuilt from `README.md`, `DOCUMENTATION.md` and `CHANGELOG.md` at each release tag and deployed to goplesk whenever a release is published (`site/`, `.github/workflows/site.yml`). Pages carry search descriptions, link-preview cards and structured data; the sitemap lists only the latest docs.

## [v1.40.0] - 2026-11-18

### Added
- **`Panel.URL(origin)`**: the public address used for links in emails (password reset, email verification). Without it the `APP_URL` environment variable is used.

### Security
- **Password-reset poisoning**: reset and verification links were built from the request's `Host` header, which the client controls, so a forged host could send a real reset token to another site. They now use `Panel.URL` or `APP_URL`; the request host is only a last resort, with a warning.

### Fixed
- **Authenticator apps listed the user's internal id**: the two-factor setup (web and API) now labels the account with the email from `Accounts.Profile` when there is one.
- **GoLaravel v1.17.2**: two-factor codes accept one step of clock drift either side again (only the current 30-second code worked).

## [v1.39.1] - 2026-11-17

### Changed
- **GoLaravel v1.17.1**: panels using `Panel.Sessions(mgr, ...)` no longer build golaravel's default session manager (no "no SecretKey" warning at startup), and the session CSRF check compares tokens in constant time.

## [v1.39.0] - 2026-11-17

### Changed
- **Roles are given per panel and tenant (role bindings)**: `RoleStore` now keeps `RoleBinding{UserID, Role, Panel, Tenant}` (`*` = all) instead of a flat user → roles list. Permissions come from the bindings covering the current panel and tenant; users need a binding to enter a panel (`RolesConfig.RequirePanelAccess`, default on); `roles.manage` everywhere defines roles and grants anything, the new `roles.assign` lets tenant admins grant within their tenant only roles whose permissions they hold. `RolesConfig.Panels` / `Tenants` list where roles can be given; the screens, API (`POST/DELETE /roles/bindings`) and Flutter show and edit bindings. **Upgrade:** `sqlstore.Migrate` turns existing assignments into `*`/`*` bindings; custom `RoleStore` implementations must replace `UserRoles`/`SetUserRoles`/`RoleUsers` with `ListBindings`/`AddBinding`/`RemoveBinding`.

### Added
- **Flutter tenant switcher**: panels with tenancy get a tenant menu in the Flutter topbar; the chosen tenant is sent as `X-Tenant-ID` (checked against the user's tenants by the panel) and remembered on the device. `/tenants` now always returns `{key, name, avatar}`, and the schema reports `tenancy` and the current `tenant`.
- **Flutter app in other languages**: the app's own words (about 220 buttons, dialogs and messages) are translated through `tr()`; boot sends `ui_translations` for the user's language. Arabic, German, Spanish and French are built in, `Panel.UITranslations(locale, map)` adds or overrides any language, and a test fails when a new app string has no translation.

## [v1.38.0] - 2026-11-17

### Added
- **Roles and permissions**: `Panel.Roles(store, RolesConfig{Permissions, FindUsers, EnforceResources})` with an in-memory store or `sqlstore.Roles()`. A Roles screen (web, API `/roles`, `/roles/users`, Flutter) creates roles, ticks permissions (generated per resource, `roles.manage`, `*`, your own) and assigns them to users; resources without their own `Can*` checks enforce them, and `filament.Permission` reads them. Changes that would remove your own `roles.manage` are refused.

## [v1.37.0] - 2026-11-17

### Added
- **Reorder in Flutter**: reorderable tables get a Reorder button in the Flutter list (a drag list of the page's rows). `filament.ReorderOffset(ctx)` gives `OnReorder` the position of the first id (web and API send the page's start).
- **Widget visibility**: every built-in widget has `VisibleWhen(fn)` (and `CanView`), like `FlutterWidget`.
- **Flutter language and RTL**: the app lays itself out right to left when the panel's language is RTL, sends the chosen language as `Accept-Language`, and offers a language menu (account menu) when the panel has several `Locales`; the choice is remembered on the device.
- **Accept-Language**: panels with `Locales` pick the first supported language from the `Accept-Language` header when no `?lang` or cookie chooses one (API clients).
- **Kanban board**: `Resource.Kanban(KanbanConfig{Field, Columns, Title, Description})` shows records as cards in columns (web board page, API `/board` and `/board/move`, Flutter Board view); moving a card is a validated, permission- and conflict-checked edit of that field.

### Fixed
- **Reordering pages and filtered lists**: only the current page's ids were sent, with nothing telling where the page starts, so saving positions on page 2 collided with page 1. Drag handles also showed while searching, filtering, grouping or sorting by another column, where the visible order is not the real one; they now show only on the plain list (or sorted by the reorder column).
- **Reorder without a handler** answered success; it is now 404.
- **Security: tenant could be chosen by the request**: without a `TenantLoader`, the tenant named by the `X-Tenant-ID` header, the tenant cookie, the path or the subdomain was trusted as is, so a user could act in another tenant. With a loader that returned no tenants, the raw key was used too, and a tenant guessed before the user was known stayed in place. Now only tenants from `TenantLoader`, or keys allowed by the new `TenantConfig.CanAccessTenant(ctx, key)`, are used. **Upgrade:** panels using tenancy without a `TenantLoader` must set `CanAccessTenant`, otherwise no tenant is selected.
- **API tenant switch** accepted any tenant key and did not call `OnTenantSwitch`; it now checks membership like the web switch (403 otherwise), calls the hook and sets a Secure cookie on HTTPS.
- **Hidden widgets leaked data**: the web dashboard ignored a widget's `CanView`, and `/widgets/:id/data` (web and API) served any widget's chart data by id. Hidden widgets are now left out everywhere and their data answers 404.
- Removed a stray `pkg/filament/api.go.orig` committed by accident.

## [v1.36.0] - 2026-11-17

### Added
- **Bulk edit**: `Resource.BulkEditable(fields...)` and `OnBulkUpdate` set one field on many selected records (web *Change Selected* bulk action, Flutter *Change* button, `POST /resources/:slug/bulk-update`), with field validation and per-record `CanEdit` / trashed checks; failures are reported per record. `tables.EditBulkAction()`.
- **Background jobs**: `Panel.BackgroundJobs(JobsConfig)` runs exports (web; API with `background=1`) and imports (web preview flow; API with `background=1`) after the request, with progress, a notification and a download link when done. `/admin/jobs/:id` page, API `/jobs`, `/jobs/:id`, `/jobs/:id/download` (owner only). Flutter exports use server jobs when the panel has them; `adminSaveFile` can be replaced.
- **Impersonation**: `Panel.Impersonation{CanImpersonate, OnImpersonate}` lets allowed users sign in as another user (web, with `Panel.Sessions`) via `ImpersonateURL(id)`, shows a banner with *Return to my account*, blocks account changes and nested impersonation while impersonating; `filament.ImpersonatorID(ctx)`.
- **Flutter notification bell**: with `Panel.DatabaseNotifications`-style notifications on (`schema.notifications`), the Flutter topbar shows a bell with the unread count (checked every minute) and a list to read, open (action links; background-job downloads go through the API), mark all read and clear.

### Fixed
- **Web bulk actions needed delete rights**: every bulk action (export, restore, ...) was refused without `CanDeleteAny`; only bulk delete (and unknown actions) need it now.
- **API bulk delete hid errors**: without a bulk delete handler, per-record delete errors were ignored and the request reported success.
- **Broadcast notifications (memory store)**: one user marking a notification sent to everyone as read marked it read for every user; reads are now per user, as in the SQL store. `List` returns copies sorted newest first (the user's own and broadcast notifications were not interleaved by time).

## [v1.35.0] - 2026-11-17

### Added
- **Edit conflicts for inline cells and related records**: rows of a `Versioned` resource carry their version (`data-version` on the web, `row_meta.version` in the API); inline cell saves send it, get 409 when the record changed meanwhile, and return the new version. `RelationManager.Versioned(fn)` checks related-record edits (web modal and API, version in the relation form). The version is only compared after edit rights are checked.
- **Self-registration and email verification**: `Accounts.Register` turns on `/register` (web) and `POST /api/register` (with `Panel.Registration()`); `Accounts.EmailVerified` / `MarkEmailVerified` / `SendVerificationLink` send a signed verification link and keep unverified users on a "verify your email" page (web) or a 403 `email_unverified` (API). Flutter gets a sign-up screen and a verify-email screen (`AdminStage.verifyEmail`).
- **Account screens in Flutter and the API**: `/account` (profile), `/account/password`, `/account/two-factor/*` (setup, confirm, turn off, new recovery codes) and `/forgot-password` for bearer-token clients; `boot.auth.accounts` lists what is available. The Flutter app adds a *Your account* screen, a *Forgot your password?* dialog and the two-factor code step at sign-in.
- **Two-factor recovery codes**: with `Accounts.RecoveryCodes` / `SaveRecoveryCodes`, turning two-factor on makes 8 single-use codes (shown once, stored as SHA-256 hashes) that work at the sign-in challenge in place of an authenticator code. The profile shows how many are left and can make a new set; turning two-factor off removes them.
- **Flutter phone layout**: the card list now shows group headers, group subtotals and the "This page" / "All results" summaries, like the table.
- **Import preview and Excel**: imports (web, API, new Flutter Import dialog) now preview the file first: columns are matched to form fields (editable), every row is validated, and the problems are listed before the valid rows are imported. `.xlsx` files can be imported; exports gain `format=xlsx` and `columns=`. API: `dry_run`, `mapping`, `file_base64`; results include per-row field errors (`rows`). Resources report an `import` ability to API clients.
- **Saved views**: `Panel.SavedViews(store)` lets users save the current list state (search, sort, filters, advanced search, columns, grouping, page size) under a name and share it; a *Views* menu on web and Flutter lists, applies and deletes them. `SavedViewsShareable` controls sharing; `sqlstore.Views()` keeps them in the database. API under `/resources/:slug/views`.
- **Record history**: `activitylog.EnableAuditLog` now gives a resource a history provider (`Resource.History`): the web view/edit pages show a *History* section, `GET /resources/:slug/:id/history` serves it, and the Flutter record form has a History button. `HistoryVisible`, `EnableAuditLogWith(res, AuditOptions{Except, NoHistory})`, `filament.SetCreatedID`. Inline cell edits and bulk deletes are logged.

### Fixed
- **API sign-in skipped two-factor**: users with two-factor sign-in on could get an API token (and sign in to the Flutter app) with the password alone. `POST /login` now returns a challenge, and the token is only handed out by `POST /login/two-factor` after a valid code.
- **Imports skipped form validation**: imported rows went straight to `OnCreate`, without the create form's rules. They are now validated like the create form.
- **Web Export ignored the list's filters**: the Export header action always exported every record as CSV. It now offers CSV and Excel of the current search, filters, advanced search and sort.
- **Header actions hidden**: when a resource allowed creating records, the list replaced the table's header actions (Import, Export, custom ones) with the New button.
- **Audit log diffs**: updates compared the whole stored record with the submitted form, so untouched fields showed as removed and differently named keys (`FullName` / `full_name`) as changed; only real changes are recorded now, and no-op saves are not logged.
- **Audit log stored secrets**: password values were stored in created / updated entries. Password fields and `*password*` / `*secret*` / `*token*` fields are now hidden.
- **Web edit form empty for struct records**: the edit page only filled the form when records were maps. Struct records now fill it too (loose name matching); password fields are never filled.
- **Soft deletes**: the "trashed" filter is now part of the API schema, so the Flutter app can show and restore trashed records. Trashed records can no longer be edited, inline-edited or deleted again (409; the web edit page offers Restore). Restore and force delete fall back to the resource's delete permission (`CanDeleteAny`) when `CanRestore` / `CanForceDelete` are not set, answer 404 on resources without soft deletes or handlers, and report handler errors instead of claiming success (single and bulk).

## [v1.34.0] - 2026-11-17

### Added
- **Account screens (web engine)**: `Panel.Accounts(...)` adds a profile page (name and email), change password, forgot / reset password and two-factor sign-in with an authenticator app (set up and turned off from the profile page). Built on golaravel's hash, reset-token broker, TOTP, cache and sessions; reset and two-factor requests are throttled, codes and reset links are single-use, and a password change signs out the user's other devices.
- **Range filters (`pkg/tables`)**: `DateRangeFilter` and `NumberRangeFilter`, with web inputs and a Flutter range dialog (date picker for dates). The value is `"from,to"`; `Condition` / `Rules` turn it into advanced-search rules for `BuildAdvancedSearchSQLFor`, and `Matches` checks in-memory values. New `tables.FilterValues(query)` collects a request's filter values.
- **Table summaries and grouping**: `Summarize(...)` on columns (sum, average, count, min, max) for the page and each group, `Resource.SummariesUsing` for totals over all matching records (also sent as `summaries` by the API), and `Table.Groups` / `DefaultGroup` for grouped rows with headers and subtotals. Web tables and the Flutter list.
- **Edit-conflict detection**: `Resource.Versioned(fn)` makes edit forms (web and Flutter) send the version they were opened with (`_version`); a save after someone else's change is refused with 409 and offers Reload or Overwrite. The form and record API responses include `version`; `filament.ExpectedVersion(ctx)` gives `OnUpdate` the expected version for a conditional write. Inline cell edits are not checked.

### Fixed
- **Topbar user menu**: the web topbar showed a fixed "Administrator" label with no way to sign out, and the user menu (`Panel.UserMenu`) was never rendered. It now shows the user's name with Profile (when available), Sign Out and custom items.
- `Profile()` and `PasswordReset()` were flags with no screens behind them; with `Accounts` configured they now have pages.
- **Web checkbox filters**: only the first checked value of a refined filter reached the list handler. Repeated `filter_*` values are now joined with `,`, as the API and Flutter already sent them.
- **Web pagination links** dropped the search, sort, page size and filters; they now keep the list state.

## [v1.33.1] - 2026-11-17

### Fixed
- **Advanced search SQL (`pkg/tables`)**: `BuildAdvancedSearchSQL` only produced Postgres `$N` placeholders, so the query failed on SQLite and MySQL. New `BuildAdvancedSearchSQLFor(cond, columns, dialect)` uses `?` placeholders for SQLite and MySQL (and `CAST(... AS CHAR)` on MySQL). `BuildAdvancedSearchSQL` keeps its Postgres output.
- **LIKE wildcards**: `%` and `_` typed into contains / starts with / ends with rules are now matched literally (`ESCAPE '!'`) instead of matching everything.

## [v1.33.0] - 2026-11-17

### Added
- **Flutter lists (`flutter/gofilament_admin`)**:
  - **Resizable columns**: drag a header's handle to set a column's width, double-tap it to go back to automatic. Widths are remembered per resource, like the column picker.
  - **Refined filters**: `RefinedFilter` filters open a checkbox list with the server's live counts and send the checked values (`filter_<column>=a,b`). Before, they showed as single-choice menus.
  - **Advanced search**: resources with `AdvancedSearch(cols...)` get a rule builder (field, operator, value, match all or any) sent as `advanced_search`, which `tables.GetAdvancedSearch` parses. Export uses the same rules.

## [v1.32.0] - 2026-11-17

### Added
- **Panel login on golaravel sessions**: `Panel.Sessions(mgr, users)` runs the Templ engine's sign-in, sign-out and CSRF on golaravel's session manager (any driver: SQL, Redis, file, memory, cookie), using `auth.Login` / `auth.Logout`. Sessions survive restarts with a persistent driver, are linked to the user (`mgr.DestroyUserSessions`), and `auth.User(c)` works in app handlers. Requires golaravel v1.17.0.
- **`Panel.BearerGuard(guard)`**: authenticate API / Flutter bearer tokens with a golaravel guard such as `auth.BearerGuardFunc(jwt, provider)`.
- **Opt-in demo account button (`flutter/gofilament_admin`)**: `GoFilamentAdmin(demoLogin: DemoLogin(email:, password:, label:, debugOnly:))` shows a "fill in the demo account" button on the sign-in screen. Without the option there's no button, the package contains no credentials, and by default (`debugOnly: true`) the button only appears in debug builds.

### Security
- **Legacy scaffold demo shortcuts (`flutterclient.GenerateFlutterAdmin`)**: the generated sign-in screen showed three "quick demo" chips that fill in `admin` / `admin123`, including in release builds. They are now inside a `kDebugMode` check, so release builds of generated apps never offer an account.

### Deprecated
- `Panel.WebSessionsUsing` and the in-memory web session fallback: use `Panel.Sessions`. Using the `TokenValidator` token as the web login cookie is superseded by `Panel.Sessions` too (it stays supported for bearer tokens).

## [v1.31.0] - 2026-11-16

### Breaking
- **Tenant switch:** a GET to `<panel>/tenant/switch` from outside the panel (scripts, bookmarks) shows a confirmation page; programmatic callers should POST.
- **Support API:** clients can no longer choose ticket IDs or claim `user_id` / `user_email` / `tenant_id`. Posting to a ticket that doesn't exist answers 404 instead of creating it. By default, support staff are signed-in users who pass `CanAccess`; use `Panel.SupportStaff` to narrow that.
- **GET delete / restore / logout from outside the panel** (scripts, bookmarks, old browsers without `Sec-Fetch-Site`) now gets a confirmation page instead of acting. Use POST for programmatic calls.

### Security
- **Cross-site requests**: every state-changing web (non-API) panel request now goes through `net/http.CrossOriginProtection` (Sec-Fetch-Site / Origin), so a form on another site can no longer create, edit, delete, bulk-act or run actions. Non-browser clients that send neither header are unaffected. `Panel.TrustedOrigins(...)` allows extra origins.
- **GET deletes and logout**: delete, restore, force-delete, relation-delete and logout links act on GET only when the browser reports `Sec-Fetch-Site: same-origin`. Any other GET shows a confirmation page that POSTs, because SameSite=Lax cookies are sent on cross-site top-level GETs.
- **Notification stream**: `GET <panel>/notifications/stream` required no access check and took the user from a client-sent `X-User-ID` header, so anyone could read anyone's notifications. It now requires panel access and uses the authenticated user.
- **Tenancy**: the tenant was resolved before the user, so a `TenantLoader` that filters by membership saw no user, and any tenant key in a cookie or header was accepted. It is now resolved again once the user is known. With a `TenantLoader`, switching to a tenant it does not list answers 403. The tenant cookie is `Secure` on HTTPS.
- **Open redirects**: locale and tenant switches redirected to any `Referer`. They now only return to a path on the same host.
- **Support API: tickets were open to anyone.**
  - **Reading and writing any ticket:** `POST /support/message` took any `ticket_id`, returned the whole ticket (every message, the customer), and created a ticket under a client-chosen ID when it didn't exist.
  - **No access check at all:** `GET /support/audio/:id` served voice recordings, and `POST /support/escalate` changed tickets.
  - **Claimed identities:** `user_id`, `user_email` and `tenant_id` from the request body were trusted.
  - **The fix:** identity now comes from the session (visitors are `guest`), new tickets get a 128-bit server-generated ID, and every ticket operation needs the ticket's owner or support staff in scope (`Panel.SupportStaff`). "Not yours" answers 404. Escalating to the super admin panel is staff-only, customers list only their own tickets, and recordings are only ever served as audio.
- **Global search** listed records from every searchable resource without `CanViewAny` / `CanView`; both checks now apply.
- **Reordering** (web and API) only checked panel access; it now needs edit rights on every reordered record.
- **CSV export** wrote cells starting with `=`, `+`, `-` or `@` as-is (spreadsheet formula injection); such cells, other than plain numbers, are prefixed with a quote.
- **Notification links** allow only `http(s)` and relative URLs, so a `javascript:` link can't run script.
- **Tenant switch from another site**: `GET <panel>/tenant/switch` now switches only when the browser reports `Sec-Fetch-Site: same-origin` (a click inside the panel). Any other GET shows a confirmation page that POSTs, so a link or image on another site can't silently change the tenant a signed-in user is working in.
- **In-memory web sessions** log a one-time warning on the first web login without a persistent store (`Panel.WebSessionsUsing`, `pkg/sqlstore`) or a `TokenValidator`, since such sessions are lost on restart and not shared between instances.

### Changed
- **GoLaravel v1.16.0**: 128-bit support ticket IDs (`support.GenerateTicketID`).
- **GoLaravel v1.15.0**: fixes a 2FA bypass in its auth workflows (challenge tokens worked as access tokens), throttles logins and 2FA, and recovers panics in scheduled tasks, event listeners and queue jobs. GoFilament doesn't use those workflows.
- **GoLaravel v1.14.0**: security pass, covering broadcast channel authorization and the WebSocket origin check, a random storage signing key, a tenant `Authorize` option, required STARTTLS, and limits on HTTP responses and metrics. GoFilament's notification stream uses a public SSE channel that it authorizes itself, so it is unaffected.
- **GoLaravel v1.13.0**: form method spoofing (`_method` / `X-HTTP-Method-Override`) now routes POST forms to PUT, PATCH and DELETE handlers; `.env` parsing fixes (export lines, inline comments, escapes).
- **GoLaravel v1.12.0**: request body read timeout (2 minutes by default, per-route override); cache stampede protection and atomic `Pull`; new validation rules (`Password()`, `exclude_*`, `required_array_keys`, `dimensions`); a working `make:oauth` scaffold.
- **GoLaravel v1.11.0**: JWTs signed with public/private keys (RS256, ES256, EdDSA) with JWKS and key rotation; `middleware.RateLimiter` delegates to `pkg/ratelimit`; `ratelimit.ThrottleMax` routes no longer share one counter.
- **GoLaravel v1.10.0**: CI with real MySQL / Postgres / Redis integration tests; one shared Redis client; atomic Redis rate limiting (bursts can no longer exceed the limit); delayed jobs on any queue; fixes for SQL cache increments on Postgres, SQL cache locks on MySQL and a container singleton data race.
- **GoLaravel v1.9.0**: adds a Laravel-style validation rule engine (`validation.Make`, `Rules()` on form requests, `ValidateRequest`).
- **GoLaravel v1.8.0**: adds SQL and Redis stores for sessions, the cache and password reset tokens (`session.NewSQLDriver` / `NewRedisDriver`, `cache.NewSQLStore` / `NewRedisStore`, `auth.CacheResetTokenStore`).
- **GoLaravel v1.7.0**: fixes mail header injection and adds a telemetry `Authorize` option, Content-Security-Policy options in `SecureHeaders`, and JWT issuer / audience / key rotation.
- **GoLaravel v1.6.0**: secure defaults for sessions, CORS, request body size (32 MiB), the queue dashboard and JWT. See the GoLaravel changelog for its breaking changes. None of the changed APIs are used by GoFilament.
- **GoLaravel v1.5.0**: `go.mod` now pins the released GoLaravel (`github.com/hmmdlthf/golaravel v1.5.0`) instead of a `../golaravel` checkout, so GoFilament builds anywhere without a sibling folder. v1.5.0 brings trusted-proxy handling for `ClientIP()`. Building needs access to the private repository (`GOPRIVATE`, see the README). For local GoLaravel work, use a `go.work` workspace.

## [v1.30.0] - 2026-11-13

### Breaking
- **Server-side form validation (`pkg/filament`, `pkg/forms`)**: create, update, inline cell edits, relation forms and row-action forms are validated against the declared form, and handlers receive only the form's fields (unknown keys, disabled fields, fields hidden by `Visible` and non-dehydrated fields are dropped). Invalid input answers 422 with `{"error", "errors"}`. Updates are partial: absent keys are left alone. Handlers that relied on extra keys must declare them as fields (for example `forms.Hidden`) or opt out with `AcceptUnvalidatedInput()`.
- **Inline cell edits** only reach editable table columns (and select columns only accept their options); the fallback to `OnUpdate({column: value})` can no longer write arbitrary fields. A resource without a table but with its own `OnCellUpdate` still decides by itself.
- **Writes need a loadable, visible record**: update, delete, inline edit and bulk delete answer 404 when the record cannot be loaded and 403 when `CanView` refuses it, instead of running the handler.
- **Sign-in is throttled** by default (5 failures per client and name per minute, 20 per client): `Panel.LoginThrottle(n, window)`; `0` disables it.
- **CORS (`pkg/filament`)**: the panel API no longer reflects every `Origin` with `Access-Control-Allow-Credentials: true`. By default only same-origin requests get CORS headers. Allow other origins with `Panel.CORSAllowedOrigins("https://app.example.com")` (reflected with credentials), `CORSAllowedOrigins("*")` (any origin, no credentials) or `CORSAllowOriginFunc(fn)` (for example `http://localhost:*` during development). Native apps and server-to-server clients send no `Origin` and are unaffected. A Flutter web client served from another origin (such as `flutter run -d chrome`) needs one of these.
- **`flutterclient.GenerateAdminApp`**: existing files are no longer overwritten on re-runs, so edits to `lib/main.dart`, `pubspec.yaml`, `.gitignore`, etc. are kept. Set `AdminAppOptions.Overwrite: true` for the old behaviour.

### Security
- Update / delete / cell update used to skip `CanEdit` / `CanDelete` when `OnFind` returned an error, and never checked `CanView`; bulk delete only checked `CanDeleteAny`, and bulk restore / force delete skipped `CanRestore` / `CanForceDelete`. All of them now check every record.
- Form input was passed to handlers unchecked (mass assignment through any key, including disabled fields and, via inline edit, any column). See Breaking.
- The web create page printed handler error messages unescaped; they are escaped now.
- **Web login (`pkg/filament`)**: the login form and row action forms carry a CSRF token (`_token`, double-submit cookie, compatible with golaravel's `middleware.CSRF`). New `Panel.CSRFToken` / `VerifyCSRF` for custom pages.

### Added
- `forms.Validate(ctx, components, data, creating)` and `forms.ValidationError`; `BaseResource.AcceptUnvalidatedInput`, `BaseRelationManager.AcceptUnvalidatedInput`; `filament.ErrRecordNotFound`, `filament.ErrColumnNotEditable`; `Panel.LoginThrottle`. `Visible` and `Dehydrated` on fields are now applied on the server.
- **Typed Dart from a panel (`flutterclient.GenerateFromPanel`)**: boots the panel in-process (httptest, no network, no writes) and writes `lib/generated/{schema,models,client,pages}.g.dart` into a Flutter app: a schema and form snapshot, a model class per resource record (from the Go record type) and per form / action / relation input, a typed `PanelClient`, and the `AdminPage` list of the panel's Flutter pages. Output is deterministic; `CheckFromPanel` and `RenderFromPanel` support CI. New artisan command `commands.FlutterGenerateCommand` (`filament:flutter-generate [--out=dir] [--check]`).
- **Persistent runtime state (`pkg/sqlstore`)**: SQL-backed stores for web-engine sessions (`filament.WebSessionStore`, `Panel.WebSessionsUsing(store, userLoader)`; session ids stored hashed; `DeleteUserSessions`), notifications (`notifications.NotificationStore`, per-user read state for broadcasts), the activity log (`activitylog.Store`, filters, literal search, pagination) and support tickets (golaravel `support.Store`, transactional updates). SQLite, MySQL and Postgres; `Migrate` creates `gofilament_*` tables. The web login now reports a failure to store the session instead of signing in without one.
- **Build and embed**: `Panel.FlutterFS(fs.FS)` serves the Flutter web build from any file system (for example `go:embed`) with the same behaviour as the directory server. `flutterclient.BuildWeb` runs `flutter build web --release` and, with `EmbedDir`, writes an embeddable package (`dist/` + generated `embed.go` exposing `FS`). Artisan `commands.FlutterBuildCommand` (`filament:flutter-build [--dir] [--embed=dir] [--no-generate] [-- flutter args]`) regenerates the typed code first.
- **gofilament_admin renderer**: repeaters, key-value fields, real tabs and wizard steps; file and image fields (upload on pick, `adminPickFiles`, new `file_picker` dependency); trash / restore / delete-for-good on soft-deleted rows; a remembered column picker; chart widgets with period filters; global search; exports saved through a save dialog on native platforms. `AdminApi.upload`, `restoreRecord`, `forceDelete`.
- **Uploads API**: `POST <panel>/api/resources/<slug>/uploads?field=` stores a file for a form's file field after checking `MaxSize` and `AcceptedFileTypes` against the sniffed content; files go to the field's storage disk or `Panel.UploadsUsing(fn)`. `FileUploadField.CheckUpload`, `GetDisk`, `GetDirectory`, `PreservesFilenames`; the server also checks the number of files a file field receives.
- **Row meta for soft deletes**: `trashed`, and for trashed rows `restore` / `force_delete` (per record, `CanRestore` / `CanForceDelete`), with update, delete and custom actions turned off.
- **Custom Flutter components**: `forms.Custom(name, component)` (with `.Props`, `.Rule` checked on the server), `tables.CustomColumn[T](name, component)` and `filament.FlutterWidget(id, component)` (`.Data` computed per request, `.Visible`). gofilament_admin renders them through `GoFilamentAdmin(components: AdminComponents(fields:, cells:, widgets:))` with `AdminFieldContext`, `AdminCellContext`, `AdminWidgetContext`, and falls back safely when one is missing. The generator creates `lib/components/{fields,cells,widgets}/<name>_<kind>.dart` stubs once, typed `<Name><Kind>Props` classes inferred from the Go props, and `panelComponents` in `registry.g.dart`. `forms.Node` and `tables.ColumnDTO` gain `component` / `props`; widgets with `CanView(ctx) bool` are left out of `/api/widgets` for users they reject.
- **`resources/flutter` convention**: hand-written Flutter pages live in `lib/pages/<id>_page.dart` (class `<Id>Page`); `GenerateFromPanel` also writes `registry.g.dart` (`panelAppPages`) and creates a stub for each declared page without a file (never overwriting one). New commands `make:filament-flutter-app` (typed app in `resources/flutter`, `AdminAppOptions.Typed`) and `make:filament-flutter-page <id>`; `flutterclient.PageFile`, `PageClass`, `PageStub`, `commands.DefaultFlutterDir`.
- **`filament.FlutterPage(id, label)`**: a page drawn only by the Flutter client (`FlutterPager` for your own page types). The schema lists the pages the user may open in `client_pages`.
- **`filament.Endpoint[Req, Res](name, method, path, fn)`** + `Panel.Endpoints(...)`: typed JSON endpoints under `<panel>/api` behind the panel's authentication (`.Authorize`, `.Describe`); the generator writes a typed Dart method for each.
- `filament.WithClientGenerator` (in-process identity for the generator; not reachable over HTTP), `Panel.GetResources`, `Panel.GetPages`, `Panel.GetEndpoints`, `BaseResource.RecordType` / `DescribeActionForms`, `BaseRelationManager.RecordType`.
- `forms.Node.DynamicOptions` (`dynamic_options`): marks select options resolved per request (`OptionsUsing`).
- **gofilament_admin**: `GoFilamentAdmin(initialSchema: ...)` / `AdminController.initialSchema` draw the shell from a compiled-in snapshot when a session is stored, then switch to the live schema (`schemaIsLive`); `AdminPage.serverControlled` shows a page only when the live schema lists it; `AdminApi.find`; `GfJson` and `TypedPage` for generated code.
- **Web engine login**: `POST <panel>/login` now calls the `AuthValidator` and starts a session in an HttpOnly, SameSite=Lax cookie scoped to the panel path (`Panel.SessionCookieName()`); `GET`/`POST <panel>/logout` ends it. With a `TokenValidator` the cookie carries the validator's token and is re-validated on every request; without one, an opaque id points at an in-memory session store (lost on restart, single process). The cookie is only read outside `<panel>/api`, which stays bearer-token only.
- **Web engine row actions**: a `tables.Action(name).Handle(...)` now links to `<base>/<id>/actions/<name>`, a confirm page (showing the action's form, if any) that POSTs, CSRF-checked, to run it. Visibility, `Authorize` and view permissions are checked as in the API. Actions without a runner keep their old link.
- `TableAction.GetModalHeading`, `GetModalDescription`, `GetColor`.

### Deprecated
- `flutterclient.GenerateFlutterAdmin` (the legacy scaffold): use `GenerateAdminApp` plus `GenerateFromPanel`.

### Fixed
- **`Panel.Middleware`** was stored but never applied. It now runs on every panel route, including `/api/*`, except static assets, the Flutter web bundle and CORS preflight. Call it before `Register` / `Mount`.
- **Tables / infolists**: column names resolve through the struct's `json` tag and Go initialisms (`install_id` -> `InstallID`, `remote_ip` -> `RemoteIP`, `customer_id` -> `CustomerID`), so Ent entities show those fields.
- **`flutterclient.GenerateAdminApp`**: `web/index.html` uses `<base href="$FLUTTER_BASE_HREF">`, so `flutter build web --base-href` works. The generated `.gitignore` also ignores `.flutter-plugins` and `.flutter-plugins-dependencies`.

## [v1.29.0] - 2026-11-11

### Added
- **Link row actions**: a `tables.Action` with `URL(...)` and no `Handle` is now a link action. The schema marks it `link: true`, and each visible row's metadata carries its URL under `links`. Hidden rows never receive the URL. Link actions are never run on the server.
- **Flutter admin (`flutter/gofilament_admin`)**: link actions open their URL in a new browser tab. `openLink` is exported so host apps (or tests) on other platforms can replace it, for example with url_launcher. When a URL cannot be opened, it is copied to the clipboard instead.

## [v1.28.1] - 2026-11-11

### Added
- **Flutter admin (`flutter/gofilament_admin`)**: `AdminApi.getText` for panel endpoints that return HTML or CSV (for example printable receipts).

### Changed
- **Flutter admin deep links**: `#/pages/<id>` now also opens full-screen pages, so a device such as a till terminal can bookmark a full-screen page directly.

## [v1.28.0] - 2026-11-11

### Security
- **Access checks (`pkg/filament`)**: `AuthorizeAccess` wrote the 401 / 403 response but returned a nil error, so handlers continued running for refused requests (an unauthenticated request could run a create, update or row action). It now returns `ErrAccessDenied`; every caller stops on it.
- **Relation endpoints**: previously had no permission check. Reading related rows now needs view rights on the parent record; changing them needs edit rights.

### Added
- **Reusable Flutter admin (`flutter/gofilament_admin`)**: schema-driven admin client (login, grouped navigation, dashboard stats, lists, forms, relation panels, row actions, client-side CSV / Excel export, deep links, custom page slots). `flutterclient.GenerateAdminApp` scaffolds a thin app on it.
- **Client API**: form schema JSON (`forms.Describe`), `GET /api/boot`, `/resources/{slug}/form` and `/form/options`, relation form endpoints, row action endpoints, `row_meta` in list responses, `resource_meta` and `export` in the schema.
- **Forms**: `SelectField.OptionList`, `OptionsUsing`, `SearchUsing`; `ToggleField.Default`.
- **Panels**: `BrandUsing` (per-request brand), `CurrencyUsing`, `MaxPerPage`, `ExportMaxRows` / `ExportMaxRowsUsing`, `APIErrorHandler`; `FromContext`, `RelationParentID`.
- **Tables**: `TableAction.Handle` / `Form` / `Authorize` / `SuccessMessage`, `BadgeColumn.Labels`, `Money("")` uses the panel currency, richer column metadata.
- **Ent adapter**: list search / sort / filter, `BindRelation`, eager-loading `Query` hooks.

### Fixed
- Ent adapter form mapping (initialism setters such as `SetCategoryID`, empty values, JSON numbers, `TextUnmarshaler` targets).
- Generated Flutter client compiled with errors (duplicate methods, missing import).

## [v1.27.0] - 2026-11-10

### Added
- **Ent Adapter List Options (`pkg/entdriver`)**:
  - Resource lists bound with `entdriver.Bind` now apply quick search, equality filters and ordering. Configure with `Config.SearchColumns`, `SortColumns`, `FilterColumns` and `DefaultSort`.
  - New `ListOptions`, `ApplyListFilters`, `ApplyListOrder`, `ApplyListOptions` and `ExecuteListQuery`; the total is counted before `ORDER BY` / `LIMIT`.
- **API Error Mapping (`pkg/filament`)**:
  - `ErrForbidden`: operations denied by an authorization callback now answer `403` instead of `500` / `400`.
  - `Panel.APIErrorHandler(fn)`: map handler errors to an HTTP status and a client-safe message (for example unique-constraint violations to `409`).

### Fixed
- **Ent Adapter Form Mapping (`pkg/entdriver`)**:
  - Form keys are mapped to Ent setters using Go initialisms (`category_id` -> `SetCategoryID`, `image_url` -> `SetImageURL`); such fields were silently skipped before.
  - Empty input clears optional fields on update and is skipped for non-string fields on create.
  - JSON numbers convert without exponent notation; `encoding.TextUnmarshaler` targets such as `uuid.UUID` are supported.
- **Flutter Client Generator (`pkg/flutterclient`)**:
  - The generated client compiles again (duplicate `saveLocale` / `restoreLocale`, missing `shared_preferences` import).
  - On web the API base is derived from the page origin and first path segment, so one build serves several panels and any host.

## [v1.26.0] - 2026-11-09

### Added
- **AI Support Concierge & Multimodal Voice Feature Request System (`pkg/support`, `github.com/golaravel/golaravel/pkg/support`)**:
  - **Dual Engine Tier-1 AI Concierge & Seamless Live Escalation**:
    - AI conversational support agent grounded with knowledge of all framework features up to `v1.25.0`.
    - Auto-escalation trigger detection (e.g. phrases such as "speak to human", "live agent", "human representative", "unresolved") that seamlessly escalates the session to live human operators.
    - Explicit escalation actions (`EscalateToLive`, `EscalateToSuperAdmin`, `ResolveTicket`).
  - **Multimodal Voice Feature Requests in Any Language**:
    - Real-time voice audio recording submission in Sinhala (`si`), Tamil (`ta`), Arabic (`ar`), English (`en`), Spanish (`es`), German (`de`), and more.
    - Multilingual speech processor preserves original raw audio (`AudioData`, `AudioBase64`) for administrative review and audio playback.
    - Automatic speech-to-text transcription and English translation for engineering teams.
    - Automated Knowledge Base checking:
      - If requested feature already exists in the system: AI explains its presence and how to use it in the customer's native language.
      - If it is a new capability: AI evaluates complexity (simple vs complex/under review), replies in the customer's language, creates the ticket, and assigns feasibility ratings (`simple`, `complex`).
  - **Multi-Panel & Multi-Tenant Support Hierarchy**:
    - **Super Admin Panels (`panel.SuperAdminSupport()`, `support.WithScope(support.ScopeSuperAdmin)`)**: Platform-wide visibility across all tenant tickets, central escalation monitoring, and cross-panel support capabilities.
    - **Tenant Admin Panels (`panel.TenantAdminSupport("super_admin")`, `support.WithScope(support.ScopeTenantAdmin)`)**: Scoped to the active tenant, providing customer service downstream while maintaining upstream escalation to platform super admins.
  - **Persistent Support Language Cookie (`golaravel_support_lang`)**:
    - Automatic language resolution checking query (`?lang=`), cookie (`golaravel_support_lang`), or `Accept-Language` headers.
    - Seamless switching via `POST /admin/api/support/language` with 1-year persistence.
  - **Standardized Panel REST API Endpoints**:
    - `GET /admin/api/support/tickets`: List support tickets scoped to tenant or super-admin.
    - `POST /admin/api/support/message`: Send user/agent chat message with auto-escalation detection.
    - `POST /admin/api/support/voice-feature`: Ingest voice feature recordings (JSON base64 or multipart).
    - `GET /admin/api/support/audio/:id`: Stream preserved original audio files.
    - `POST /admin/api/support/escalate`: Escalate ticket to live agent or upstream super-admin panel.
    - `POST /admin/api/support/language`: Set persistent support language cookie.
    - `GET /admin/api/support/knowledge`: Query system capabilities knowledge base.
  - **Administrative Support Resource (`support.NewSupportResource`)**:
    - Pre-configured Filament Resource with inline HTML5 audio player (`RenderVoicePlayerHTML`), language flags, feasibility badges, mode indicators, and quick actions.

### Added
- **Live Chat & AI Support Concierge (`pkg/support`, `support.NewSupportResource`, `support.NewService`)**:
  - **Support Ticket Engine (`pkg/support/ticket.go`)**:
    - Complete `Ticket` domain model with `Status` (`open`, `in_progress`, `resolved`, `closed`), `Priority` (`low`, `normal`, `high`, `urgent`), `Department`, and `UserKey`.
    - Message streams with `SupportMessage` timestamps, sender types (`user`, `agent`, `ai`), and read statuses.
    - Thread-safe storage layer with `MemoryStore` supporting atomic sequences, department queries, and user history lookups.
  - **Dual Mode AI / Live Concierge Service (`pkg/support/service.go`)**:
    - `ModeAI`: Automated Tier-1 AI Concierge answers user questions based on knowledge base policies and FAQ matching.
    - `ModeLive`: Live human agent takeover with immediate socket/SSE notification and mode switching (`service.SwitchMode`).
  - **Administrative Support Resource (`pkg/support/resource.go`)**:
    - Pre-configured Filament Resource with ticket status badges, mode indicators (`AI Chat` vs `Live Chat`), priority styling, and chat timeline inspection.
- **Advanced Search Engine & Refined Filter Facets (`pkg/tables/advanced_search.go`, `res.AdvancedSearchableColumns`)**:
  - Multi-attribute refined facet searching with dynamic count calculations (`[x] In Stock (42)`).
  - Schema API metadata export for client facet rendering.

---

## [v1.24.1] - 2026-11-08

### Fixed
- **App Update Route Registration**:
  - Mounted `/version` and update check endpoints at the top panel level instead of inside the resource iteration loop.

---

## [v1.24.0] - 2026-11-08

### Added
- **Panel Versioning & Hot Update Detection (`panel.Version()`, `panel.BuildID()`, `panel.RequireReloadOnUpdate()`)**:
  - Configurable application version string and deployment build identifier.
  - Automatic `GET /admin/api/version` JSON endpoint returning version and force-reload status.
  - Web and Flutter client update banners prompting users to reload when a newer build is deployed.

---

## [v1.23.0] - 2026-11-07

### Added
- **Customizable Pre-Flutter Loading Screen (`panel.FlutterLoading()`)**:
  - Pure HTML/CSS splash loading integration rendering immediately while Flutter engine hydrates.
  - Configurable loading styles: `LoadingStyleSpinner`, `LoadingStyleBar`, and `LoadingStylePulse`.
  - Configurable branding text, subtitle, background color, primary accent color, and text color.

---

## [v1.22.0] - 2026-11-06

### Added
- **Selectable & Default Column Configuration (`res.SelectableColumns()`, `res.DefaultColumns()`)**:
  - Declarative control over which columns are visible by default and which can be toggled by end users.
  - Full metadata export in `/admin/api/schema` enabling clients to render dynamic column pickers.
  - Locale-aware column header labeling and translations.

---

## [v1.21.0] - 2026-11-05

### Added
- **Customizable Mobile Bottom Navigation (`panel.MobileBottomNavItems()`, `panel.MobileBottomNavShowLabels()`)**:
  - Dynamic bottom navigation bar slots with customizable resource IDs.
  - Label visibility toggle (`MobileBottomNavShowLabels`) for compact or detailed icon navigation.
  - Mobile pagination options: circular Floating Action Button (FAB) modal trigger (`PaginationPositionFab`) vs compact top bar (`PaginationPositionTop`).

---

## [v1.20.0] - 2026-11-03

### Added
- **Authentication Suite & Session Persistence**:
  - Panel authentication endpoints: `/admin/login`, `/admin/logout`, and token validation.
  - Configurable session duration (`SessionDuration`) and remember-me TTL (`RememberMeDuration`).
  - Scaffolding for native Flutter login screens with validation and error toasts.

---

## [v1.19.0] - 2026-11-01

### Added
- **Internationalization (i18n) & RTL Layout Mirroring**:
  - Full Arabic (`ar`), Spanish (`es`), and German (`de`) localization dictionaries.
  - Zero-dependency RTL directionality flipping across HTML/CSS (`dir="rtl"`) and Flutter (`Directionality`).
  - Interactive language switcher buttons and modal sheets.
  - Dynamic translation dictionary API (`GET /admin/api/translations`, `POST /admin/api/locale/switch`).

---

## [v1.18.0] - 2026-10-31

### Added
- **Soft Deletes & Trash Recovery Bin (`res.SoftDeletes()`, `pkg/tables.TrashedFilter`, `pkg/tables.RestoreAction`, `pkg/tables.ForceDeleteAction`)**:
  - **Resource Configuration (`res.SoftDeletes()`, `res.SoftDeleteColumn()`, `res.IsTrashed()`)**:
    - `.SoftDeletes(true)`: Enables soft-delete awareness across the entire resource with automatic trash scoping.
    - Automatic reflection and dynamic discovery of `DeletedAt` / `deleted_at` fields on models and maps.
    - Lifecycle hooks: `OnRestore(fn)`, `OnForceDelete(fn)`, `OnRestoreBulk(fn)`, `OnForceDeleteBulk(fn)`, and authorization checks `CanRestore(fn)`, `CanForceDelete(fn)`.
  - **Automatic Trashed Filter Scoping (`tables.TrashedFilter()`)**:
    - Pre-configured 3-state filter automatically injected into resource table toolbars:
      - `without_trashed` (default): Only active records (`deleted_at == nil`).
      - `with_trashed`: Shows both active and soft-deleted records.
      - `only_trashed`: Isolates soft-deleted items in the Trash Recovery Bin.
  - **Dynamic Action Swapping & Visual Styling (`pkg/tables/table.go`, `pkg/tables/action.go`)**:
    - Trashed records automatically display `[Trashed]` badge and `.table-row-trashed` highlight styling.
    - Row-level actions automatically swap: active records show `Edit` and `Delete`, while trashed records display `Restore` (`⟲`) and `Force Delete` (`🗑`) with confirmation prompts.
    - Bulk operations: Added `tables.RestoreBulkAction()` and `tables.ForceDeleteBulkAction()` with confirmation prompts.
  - **Web Endpoints & JSON REST API (`pkg/filament/resource.go`, `pkg/filament/api.go`)**:
    - Collision-free static endpoints: `GET/POST /admin/{slug}/restore` and `GET/POST /admin/{slug}/force-delete` supporting both form POSTs and query params.
    - REST API endpoints: `POST /admin/api/resources/{slug}/restore` and `POST /admin/api/resources/{slug}/force-delete`.
    - Bulk endpoints: `bulk_action=restore_bulk` and `bulk_action=force_delete_bulk` via `/admin/{slug}/bulk` and API.
  - **Activity Log Audit Trail Integration (`pkg/activitylog/observer.go`)**:
    - When `activitylog.EnableAuditLog` is attached to a soft-deletable resource, restoring automatically records `restored` events, and force-deleting records `deleted` events with `force_deleted: true`.

---

## [v1.17.0] - 2026-10-31

### Added
- **Activity Log & Audit Trail Timeline (`pkg/activitylog`, `gofilament.LogActivity`, `gofilament.EnableAuditLog`, `gofilament.NewActivityResource`)**:
  - **Core Activity & Changeset Diff Engine (`pkg/activitylog/activity.go`)**:
    - Comprehensive `Activity` model capturing `Subject` (entity type & ID), `Causer` (actor ID, name, avatar, type), `Event` (`created`, `updated`, `deleted`, `restored`, `approved`, `rejected`, `login`, custom), `Description`, `OldValues`, `NewValues`, `Properties`, `IPAddress`, `UserAgent`, and timestamps.
    - Field-level `Diff` engine with deterministic sorting, computing changed, added, and removed attributes with human-readable value representations.
    - Helper formatters: `TimeAgo` relative time ("just now", "5 minutes ago", "yesterday"), `EventColor` palettes, and `GetInitials` avatar fallbacks.
  - **Thread-Safe Storage Layer (`pkg/activitylog/store.go`)**:
    - Pluggable `Store` interface supporting `Log`, `GetByID`, `GetBySubject`, `GetByCauser`, `Query` (with multi-criteria filtering, search, and pagination), and `Clear`.
    - High-performance, concurrent-safe `MemoryStore` with atomic ID sequence generation.
    - Global default store registry (`SetDefaultStore`, `GetDefaultStore`).
  - **Fluent Activity Logger (`pkg/activitylog/logger.go`)**:
    - Chainable builder API: `activitylog.Log("description").Subject(...).Causer(...).WithDiff(old, new).Property(...).IP(...).Save()`.
  - **Vertical Audit Timeline & Infolist Component (`pkg/activitylog/timeline.go`)**:
    - Modern vertical audit timeline with continuous spine line, event-specific node icons, and colored badge chips.
    - Causer pill with circular initials badge or avatar image, display name, and causer type.
    - Relative timestamp with RFC3339 tooltip and IP/UserAgent badges.
    - **Interactive Alpine.js Diff Inspector**: Expandable changeset accordion toggle (`▾ Changes (N)`) displaying structured before/after comparison tables with red strikethrough for previous values and green pills for updated values.
    - Live client-side search input and event filter dropdown (`All Events`, `created`, `updated`, etc.) via Alpine.js (`.Filterable(true)`).
    - `infolists.Entry` integration via `activitylog.TimelineEntry("activities")` for seamless embedding inside Resource View and Edit schemas.
  - **Automated Resource CRUD Auditing (`pkg/activitylog/observer.go`)**:
    - `activitylog.EnableAuditLog(resource, store)` (or `gofilament.EnableAuditLog(res)`): Instruments any Filament Resource with zero boilerplate.
    - Intercepts `OnCreate`, `OnUpdate`, and `OnDelete` handlers, automatically extracting authenticated causers from `ctx.User()`, client IP, user agent, and computing field-level diffs against pre-update records.
  - **Pre-Configured Administrative Audit Resource (`pkg/activitylog/resource.go`)**:
    - `activitylog.NewActivityResource()` (or `gofilament.NewActivityResource()`): Ready-to-mount Filament Resource in the "System" navigation group.
    - Features event badge columns, subject/causer columns, description, IP, relative timestamps, event filters, and detailed view timeline.
  - **Table Improvements (`pkg/tables/column.go`)**:
    - Added fluent `.Value(fn)` method on `tables.BadgeColumnDef[T]`.

---

## [v1.16.0] - 2026-10-31

### Added
- **Enhanced Multi-Step Form Wizard (`forms.Wizard` & `forms.WizardStep` in `pkg/forms/advanced_layouts.go`)**:
  - **Client-Side Step Validation Gate**:
    - Automatically checks `checkValidity()` and executes `reportValidity()` on all form inputs (`input`, `select`, `textarea`) in the current step pane before advancing forward.
    - Prevents progression when invalid fields are encountered, displaying native and custom browser validation callouts directly at the offending element.
  - **Skippable & Navigation Controls (`.Skippable(bool)`)**:
    - `.Skippable(true)` allows users to click and jump freely between any steps in any sequence.
    - When `.Skippable(false)` (default), forward jumps are strictly gated behind current step validation or previously visited steps (`maxStep`), while backward navigation is always freely accessible.
  - **Dynamic Progress Bar (`.ProgressBar(bool)`)**:
    - Added high-visibility animated progress bar indicator displaying current completion percentage `((currentStep / totalSteps) * 100)%`.
    - Configurable and toggleable via `.ProgressBar(false)`.
  - **Step Badges & Status Indicators (`.Badge(string)`, `.BadgeColor(string)`)**:
    - Added contextual step badges (e.g. "Step 1", "Optional", "Final") with automatic color schemes (`primary`, `success`, `warning`, `danger`, `info`).
  - **Step Icons & Indicators (`.Icon(string)`)**:
    - Custom icon rendering supporting both raw SVG markup (`<svg...`) and icon classes (`heroicon-o-user`).
    - Completed step checkmarks (`✓`) with smooth color transition upon step completion.
  - **Customizable Actions & Buttons**:
    - `.NextActionLabel(string)` (default: `"Next →"`).
    - `.PreviousActionLabel(string)` (default: `"← Previous"`).
    - `.SubmitAction(string)` (default: `"Submit"`).
    - `.CancelAction(url string, label ...string)` for clean navigation away from the wizard workflow.
    - `.StartStep(int)` to configure custom default active steps.
  - **Responsive Mobile Counter**:
    - Compact step summary bar (`Step X of Y: Step Title`) to ensure seamless usability on mobile and compact screens without horizontal overflow.
  - **Error Auto-Activation**:
    - Automatically analyzes server-side validation error maps on form submission and pre-activates the first step containing invalid fields.

---

## [v1.15.0] - 2026-10-31

### Added
- **Advanced Table Features: Inline Cell Editing, Column Toggling & Drag-and-Drop Row Reordering (`pkg/tables`, `pkg/filament/resource.go`, `pkg/filament/api.go`, `pkg/assets/dist`)**:
  - **Inline Cell Editing (`pkg/tables/column.go`, `pkg/tables/advanced_columns.go`)**:
    - `CellContextRenderer[T]`: Interface enabling columns to access record IDs, base paths, and contextual metadata.
    - `TextInputColumn[T]`: Direct inline editing of text cells with real-time blur/enter synchronization to the backend.
    - `SelectColumn[T]`: Inline dropdown selector updating model values immediately on option change.
    - `ToggleColumn[T]`: Interactive toggle switch button with optimistic visual animation and server-side state persistence.
    - `TextColumn[T].Editable()`: Click-to-edit inline text fields with quick cancel (`Esc`) and save (`Enter`/blur).
    - Web & REST API: `POST /admin/{resource}/cell` and `POST/PATCH /admin/api/resources/{slug}/:id/cell` with custom handler support (`r.OnCellUpdate(func(ctx, id, column, value) error)`).
  - **Dynamic Column Toggling (Show/Hide) (`pkg/tables/table.go`)**:
    - `table.Toggleable(true)`: Adds a sleek "Columns" dropdown menu to table toolbars.
    - Column control methods: `.Toggleable(bool)` and `.ToggledHiddenByDefault(bool)` to configure default visibility.
    - Instant client-side show/hide via Alpine.js `:style="!visibleCols['name'] ? 'display: none;' : ''"` without full-page reloads.
    - Persistent settings: Automatically caches column visibility choices in browser `localStorage` keyed per resource path.
  - **Drag-and-Drop Row Reordering (`pkg/tables/table.go`, `pkg/filament/resource.go`, `pkg/assets/dist`)**:
    - `table.Reorderable("sort_order")`: Adds grip handle headers (`⋮⋮`) and drag handle table cells.
    - Drag & drop DOM interaction with visual drop indicator styling (`.table-row-dragging`).
    - Asynchronous reorder dispatch: Sends new record ID sequences (`POST /admin/{resource}/reorder` and `POST /admin/api/resources/{slug}/reorder`).
    - Custom callback integration: `r.OnReorder(func(ctx *filament.Context, orderedIDs []string) error)`.
  - **Client Runtime & Styling Updates (`pkg/assets/dist/filament.js`, `pkg/assets/dist/filament.css`)**:
    - Added `Filament.updateCell` and `Filament.reorderRows` helper functions with toast notifications and optimistic state indicators.
    - Added CSS for drag-and-drop handles, dragging state elevation, toggle switches, and cell-saved animations.

---

## [v1.14.0] - 2026-10-31

### Added
- **Advanced Form Fields: Rich Text Editor, File & Image Upload, Dynamic Repeater, TagsInput & ColorPicker (`pkg/forms`, `pkg/filament/resource.go`)**:
  - **Interactive File & Image Upload Field (`forms.FileUpload` & `forms.ImageUpload`)**:
    - Modern drag-and-drop dropzone with drop target highlights, upload icons, and file type/size constraint indicators.
    - Avatar circular layout mode (`avatar.Avatar()`) with hover camera action, circular preview, and custom sizing.
    - Live image preview cards for newly selected files via instant client data URLs.
    - Existing file preservation (`_existing`) with filename display, download/replace controls, and remove button.
    - Multi-file upload support (`.Multiple()`, `.MaxFiles(n)`), accepted MIME types (`.AcceptedFileTypes(...)`), and max size validation (`.MaxSize(kb)`).
    - Automatic multipart detection: forms containing `FileUpload` automatically render with `enctype="multipart/form-data"`.
  - **Full-Featured Rich Text WYSIWYG & Markdown Editor (`forms.RichEditor` & `forms.MarkdownEditor`)**:
    - **`RichEditor`**: Full WYSIWYG editing toolbar supporting Bold, Italic, Underline, Strikethrough, Headings (H1/H2/H3/P), Unordered/Ordered lists, Blockquotes, Code blocks, Hyperlinks with dialog prompt, Clear formatting, and Undo/Redo. Real-time content synchronization into hidden form inputs.
    - **`MarkdownEditor`**: Dual-mode Write and Preview tabs. Write mode offers quick markdown token insertion buttons; Preview mode renders formatted HTML in real-time.
  - **Production-Grade Dynamic Repeater Component (`forms.Repeater`)**:
    - Addable and deletable array items with unique client-side index tracking and field name scoping (`items[0][field]`).
    - Reorderable items with Move Up (`↑`) and Move Down (`↓`) controls.
    - Collapsible item cards with collapse/expand toggle (`▼` / `►`), dynamic item titles, and badge indicators.
    - Multi-column grid support inside each repeater item (`.Grid(columns)`).
    - Server-side bracket notation parser (`forms.ParseFormData`) converting incoming POST form data into structured `[]map[string]any` slices automatically in `BaseResource` handlers.
  - **Interactive `TagsInput` & `ColorPicker`**:
    - **`TagsInput`**: Interactive pill tags with remove (`×`) buttons, keyboard triggers (Enter, Comma, Backspace), autocomplete suggestions popover (`.Suggestions(...)`), and max tags enforcement.
    - **`ColorPicker`**: Brand color swatches row for quick 1-click preset selection, native HTML5 color wheel input, and hex text input with bidirectional synchronization.

---

## [v1.13.0] - 2026-10-31

### Added
- **Advanced Global Search with Typo-Tolerant Fuzzy Search & Spotlight Modal (`pkg/globalsearch`, `pkg/filament/panel.go`, `pkg/filament/resource.go`, `pkg/filament/api.go`, `pkg/assets/dist`)**:
  - **Spotlight Command Palette Modal (`⌘K` / `Ctrl+K`)**:
    - Keyboard-first command palette opening with `Cmd+K` / `Ctrl+K` or clicking the topbar command trigger.
    - Smooth backdrop blur (`backdrop-filter: blur(4px)`), centered animated modal container, and autofocus search input.
    - Full keyboard navigation: `↑` / `↓` cycle through matches with auto-scrolling highlight, `↵` navigates to the active record, `ESC` dismisses the modal.
    - Clear query button and shortcut hints in the spotlight footer.
  - **High-Performance Typo-Tolerant Fuzzy Search Engine (`pkg/globalsearch/fuzzy.go`)**:
    - Multi-tiered scoring algorithm evaluating exact matches, prefix matches, word-boundary/acronym subsequences, and Levenshtein edit distance for typo tolerance (e.g. searching "custmer" matches "Customer", "ordr" matches "Order").
    - Search highlight formatting (`globalsearch.Highlight`) wrapping matched query letters with `<mark class="spotlight-highlight">`.
  - **Cross-Resource & Navigation Search**:
    - Searches all panel navigation items and custom pages alongside database records.
    - Categorized group headers with record count indicators (e.g. `NAVIGATION (2)`, `CUSTOMERS (4)`, `ORDERS (3)`).
    - Rich record display with key-value metadata tags (`GlobalSearchResultDetails`), direct record action buttons (`GlobalSearchResultActions`), and custom URLs (`GlobalSearchResultURL`).
  - **Panel Configuration**:
    - `panel.GlobalSearch(true)`: Enables global search and spotlight modal.
    - `panel.GlobalSearchKeyBinding("k")`: Configurable keyboard shortcut trigger.
    - `panel.GlobalSearchResultsLimit(15)`: Configurable result limit per resource.
    - `panel.GlobalSearchFuzzy(true)`: Toggles typo-tolerant fuzzy ranking.
  - **Standardized REST API Endpoint**:
    - `GET /admin/api/global-search?query=...`: Returns JSON with total count, categorized groups, items, details, and actions for headless, Flutter, and mobile integrations.
    - `GET /admin/api/schema`: Includes `global_search` metadata (enabled, key binding, limit, fuzzy).

---

## [v1.12.0] - 2026-10-31

### Added
- **Custom Theme Builder & Brand Color Palettes (`pkg/colors`, `pkg/filament/theme.go`, `pkg/filament/hooks.go`, `pkg/assets/dist/filament.css`)**:
  - **Full-Spectrum Color Palette Engine (`pkg/colors`)**:
    - **11-Shade Mathematical Palette Generator**: `colors.FromHex(hex)` and `colors.FromRGB(r, g, b)` automatically derive full 11-step Tailwind/Filament scales (`50`, `100`, `200`, `300`, `400`, `500`, `600`, `700`, `800`, `900`, `950`) via HSL color space lightness/saturation interpolation.
    - **22 Built-in Presets**: Pre-configured battle-tested palettes (`Amber`, `Blue`, `Cyan`, `Emerald`, `Fuchsia`, `Gray`, `Green`, `Indigo`, `Lime`, `Neutral`, `Orange`, `Pink`, `Purple`, `Red`, `Rose`, `Sky`, `Slate`, `Stone`, `Teal`, `Violet`, `Yellow`, `Zinc`).
    - CSS variable generation: `palette.CSSVariables(role)` formats declarations for `:root`.
  - **Panel Theme & Brand Color Configuration**:
    - `panel.Colors(map[string]any{"primary": colors.Indigo, "gray": colors.Zinc, "danger": "#ef4444"})`: Registers brand color palettes with auto-resolution from presets, palettes, or raw hex codes.
    - `panel.Color("primary", "#6366f1")`: Fluent single-role color override.
  - **Typography & Font Management**:
    - `panel.Font("Poppins")`: Auto-generates Google Fonts `<link>` and injects `--font-sans` CSS variable.
    - `panel.Font("Inter", customUrl)`: Custom font CDN stylesheet integration.
  - **Custom Stylesheets, Scripts & Render Hooks**:
    - `panel.Theme("custom.css")` / `panel.Stylesheet("extra.css")` and `panel.Script("analytics.js")`.
    - **Filament Render Hooks**: Injects custom HTML at standard extension points (`PanelsRenderHookHeadStart`, `PanelsRenderHookHeadEnd`, `PanelsRenderHookBodyStart`, `PanelsRenderHookBodyEnd`, `PanelsRenderHookTopbarStart`, `PanelsRenderHookTopbarEnd`, `PanelsRenderHookSidebarNavStart`, `PanelsRenderHookSidebarNavEnd`).
  - **Dynamic Theme CSS Variables Injection**:
    - All admin layouts automatically inject `<style id="filament-theme-vars">` containing customized CSS variables into `<head>`, instantly updating primary, gray, danger, warning, success, info, and typography.
  - **REST API Schema Theme Metadata**:
    - `GET /admin/api/schema` returns `"theme"` object with `"font_family"`, `"font_url"`, `"colors"`, and `"stylesheets"` for native mobile/Flutter theme alignment.

---

## [v1.11.0] - 2026-10-31

### Added
- **Multi-Language Localization & Right-to-Left (RTL) Support (`pkg/filament/locale.go`, `pkg/filament/context.go`, `pkg/filament/panel.go`, `pkg/filament/api.go`, `pkg/assets/dist/filament.css`)**:
  - **GoLaravel v1.1.0 Integration**:
    - Direct dependency upgrade to GoLaravel v1.1.0 translation architecture (`pkg/translation`, `pkg/context`).
    - Context helper methods: `c.Locale()`, `c.Direction()`, `c.IsRTL()`, `c.Trans(key, replace...)`, `c.TransChoice(key, number, replace...)`.
  - **Panel Locale Configuration**:
    - `p.Locales("en", "ar", "es", ...)`: Configures supported admin panel languages.
    - `p.DefaultLocale("en")`: Configures fallback locale.
    - `p.LocaleLabels(map[string]string{...})`: Configures custom display names for language selectors.
    - `p.LocaleFlags(map[string]string{...})`: Configures custom emoji/icon flags.
    - Built-in default dictionary supporting 19+ languages with native labels and national flag emojis.
  - **Automated Locale Resolution**:
    - Multi-tiered resolution: URL query params (`?lang=` / `?locale=`) > Session cookie (`locale`) > GoLaravel Context locale > Configured panel defaults.
    - Strict validation fallback to default locale if an unsupported code is requested.
    - Automatically sets `Content-Language` header on HTTP responses.
  - **Interactive Topbar Language Switcher**:
    - Accessible Alpine.js dropdown pill rendered automatically in the panel topbar whenever `len(locales) > 1`.
    - Active language highlight with checkmark, flag icons, and native display labels.
    - Direction-aware popup positioning (left-aligned for LTR, right-aligned for RTL).
  - **Language Switch Endpoints**:
    - Web: `GET /admin/locale/switch?lang={code}` & `POST /admin/locale/switch` (sets persistent 1-year cookie and redirects back to `Referer` or panel base).
    - REST API: `POST /admin/api/locale/switch` (supports JSON body `{"locale": "ar"}` or query params, returns `{success, locale, direction, is_rtl, label, flag}`).
    - Schema Metadata: `GET /admin/api/schema` exposes `locale`, `direction`, `is_rtl`, `supported_locales`, `default_locale`, and `locale_labels`.
  - **RTL Layout & CSS Styling**:
    - Layout templates render dynamic `<html lang="%s" dir="%s">` across dashboard, resource CRUD pages, and login screen.
    - Comprehensive RTL CSS rules: reversed sidebar borders, notifications drawer sliding in from the left, mirrored unread notification markers, and right-aligned tables.

---

## [v1.10.0] - 2026-10-31

### Added
- **Dynamic Chart Drilldowns & Interactive Metric Dashboards (`pkg/widgets/chart.go`, `pkg/widgets/stats.go`, `pkg/filament/panel.go`, `pkg/filament/api.go`)**:
  - **Dynamic Chart Filters & Presets**:
    - Filter dropdown selector (`w.Filters(map[string]string{...})`) with default filter support (`w.DefaultFilter("7d")`).
    - Dynamic data provider `w.FilterData(func(ctx *filament.Context, filter string) ChartData)` evaluated on-demand.
    - Interactive Date-Range Picker (`w.DateRangePicker(true)`): native From/Until date inputs firing live client-side dataset updates.
  - **Click-Through Chart Drilldowns**:
    - `w.Drilldown("/admin/orders?status={label}&dataset={dataset}&value={value}")`: Segment click interception on bars, lines, and slices with automatic parameter interpolation and resource navigation.
    - Visual feedback with pointer cursor on hoverable chart elements.
  - **Live Metric Polling & Asynchronous Refresh**:
    - Configurable polling intervals (`w.Polling("10s")` / `w.Polling("1m")`).
    - Client-side chart controller (`window.FilamentCharts.update(id, filter)` & `dateRangeChange(id)`) updating datasets in place without full page reloads.
  - **Clickable Stat Cards**:
    - `Stat.URL(targetUrl)`: Wraps KPI stat overview cards in interactive links with hover shadows for instant drilldowns to filtered resource tables.
  - **Dynamic Dashboard Grid Layout**:
    - `renderDefaultDashboard` automatically arranges registered panel widgets in a responsive CSS grid respecting `Sort()` and `ColumnSpan()`.
  - **Widget Dynamic Data Endpoints & REST API**:
    - Web AJAX endpoint: `GET /admin/widgets/:id/data?filter=...&from=...&until=...`
    - REST API single widget data: `GET /admin/api/widgets/:id/data?filter=...`
    - REST API metadata & evaluation: `GET /admin/api/widgets` with rich metadata, chart types, active filters, and evaluated datasets.

---

## [v1.9.0] - 2026-10-31

### Added
- **High-Throughput Data Streaming (Export Engine)** (`pkg/filament/resource.go`, `pkg/filament/api.go`, `pkg/tables`):
  - Direct HTTP chunked streaming for large datasets ($O(\text{chunk size})$ memory footprint) with periodic `http.Flusher` flushes.
  - Multi-format support: **CSV** (`text/csv`), **TSV** (`text/tab-separated-values`), and **JSON** (`application/json`).
  - Dynamic inspection of configured table columns and labels, extracting raw and formatted values with automated HTML tag stripping for clean data.
  - Comprehensive query filtering: query strings (`search`, `sort`, `direction`), custom filters (`filter_*`), and explicit IDs (`?ids=1,2,3`).
  - Bulk action integration: `tables.ExportBulkAction()` natively hooks into row selection checkboxes.
- **Interactive Column-Mapping Import Engine** (`pkg/filament/resource.go`, `pkg/filament/api.go`, `pkg/tables`):
  - Web import page (`GET /admin/{resource}/import`) with sample CSV download link, file selector, and auto-mapping overview.
  - Auto-normalization of column headers (case-insensitive, whitespace, hyphen, and underscore canonicalization).
  - Explicit column mapping overrides (`mapping[source]=target`).
  - Row-by-row batch insertion via `r.onCreate` with failure tracking and error reporting.
  - Real-time notification dispatch via `notifications.Send(...)` for completion and warnings.
  - REST API import & export endpoints:
    - `GET /admin/api/resources/:slug/export` (supports `format=csv|tsv|json`, `ids`, `search`, filters).
    - `POST /admin/api/resources/:slug/import` (supports multipart file upload, JSON array batches `{"data": [...]}`, and raw CSV string payloads `{"csv": "..."}`).
- **Table DSL Extensions**:
  - `tables.ImportAction[T]()` and `tables.ExportAction[T]()` for table header action bars.
  - `.Label(string)` chaining methods for `BadgeColumnDef`, `ImageColumnDef`, and `ToggleColumnDef`.
  - Column and action accessors on `tables.Table[T]` (`GetColumns()`, `GetHeaderActions()`, `GetActions()`, `GetBulkActions()`, `ExtractFieldValue()`, `ExtractRecordID()`).

---

## [v1.8.0] - 2026-10-31

### Added
- **Advanced Form Components: Wizard & Repeater (`pkg/forms/advanced_layouts.go`, `pkg/forms/form.go`)**:
  - **Sequential Multi-Step Wizard (`forms.Wizard([*forms.WizardStep])`)**:
    - Stepper navigation bar with interactive step pills and connecting progress bars.
    - Completed step checkmarks (`✓`), active step highlight, and pending steps.
    - Automatic validation error detection: auto-activates the step containing failing fields.
    - Built-in Next, Previous, and customizable Submit (`SubmitAction`) buttons.
  - **Dynamic Line-Item Repeater (`forms.Repeater(name)`)**:
    - In-place dynamic row additions with template cloning (`<template id="tmpl_...">`).
    - Client-side row removals and counter updates.
    - Scoped array field names: automatically formats child inputs as `items[0][field]`, `items[1][field]`, etc.
    - Constraints: `MinItems`, `MaxItems`, and customizable `AddActionLabel` / `ItemLabel`.
  - **Recursive Nested Field Resolution**:
    - Enhanced `form.GetField(...)` to resolve fields deeply nested inside sections, grids, fieldsets, splits, wizards, and repeaters.

---

## [v1.7.0] - 2026-10-31

### Added
- **Real-Time Database Notifications Drawer & SSE Push (`pkg/notifications`, `pkg/filament/panel.go`, `pkg/filament/api.go`)**:
  - `NotificationStore` interface and `MemoryNotificationStore` thread-safe in-memory database notification persistence.
  - `notifications.Send(user, notif)` and `notifications.SendToAll(notif)` dispatchers with automatic real-time broadcast over GoLaravel's `pkg/broadcast` hub.
  - **Topbar Notification Bell & Live Badge**:
    - Animated bell button displaying unread badge count (`#notif-unread-badge`).
    - Real-time increment and decrement on new alerts and read actions.
  - **Slide-Out Notification Drawer**:
    - Animated slide-in right drawer (`#filament-notifications-drawer`) accessible from anywhere in the admin panel.
    - View notification title, formatted body text, timestamp, and optional call-to-action link.
    - Inline "Mark as read" button on unread notification items.
    - Drawer header controls: "Mark all read", "Clear all", and close drawer.
  - **Server-Sent Events (SSE) Real-Time Stream**:
    - `GET /admin/notifications/stream`: Real-time SSE endpoint streaming new alerts directly into connected browsers.
    - Auto-injected client listener (`Filament.initSSE(...)`) displaying toast popups and updating drawer state without page refreshes.
  - **Web Endpoints & REST API**:
    - `GET /admin/notifications` & `GET /admin/api/notifications`
    - `POST /admin/notifications/mark-read` & `POST /admin/api/notifications/mark-read`
    - `POST /admin/notifications/mark-all-read` & `POST /admin/api/notifications/mark-all-read`
    - `POST /admin/notifications/clear` & `POST /admin/api/notifications/clear`

---

## [v1.6.0] - 2026-10-31

### Added
- **Interactive In-Place Relation Managers (`pkg/filament/relation.go`, `pkg/filament/resource.go`, `pkg/filament/api.go`)**:
  - `RelationManager` interface & `BaseRelationManager[T any]` generic implementation for embedding related child models directly into parent resource View and Edit screens.
  - **In-Place Web Operations (Modals & AJAX)**:
    - Dedicated child data table with columns, sorting, pagination, and search.
    - Header action `+ New [Relation]` opening in-place Alpine.js Create Modal without leaving the parent page.
    - Row action `Edit` opening in-place Edit Modal pre-filled with child record data.
    - Row action `Delete` with confirmation modal deleting/detaching the related record in-place.
    - Automatic redirection back to the parent edit screen (`/:id/edit`).
  - **Interactive Multi-Relation Tab Bar**:
    - Automatically generates an Alpine.js responsive tab bar (`activeRelTab`) when multiple relation managers are attached to a resource (e.g. Orders, Invoices, Addresses).
  - **Standardized REST API Endpoints for Nested Relations**:
    - `GET /admin/api/resources/:slug/:id/relations`: Metadata discovery of all attached relation managers.
    - `GET /admin/api/resources/:slug/:id/relations/:rel`: Paginated JSON listing of related child records.
    - `POST /admin/api/resources/:slug/:id/relations/:rel`: In-place record creation via REST.
    - `PUT /admin/api/resources/:slug/:id/relations/:rel/:child_id`: In-place record update via REST.
    - `DELETE /admin/api/resources/:slug/:id/relations/:rel/:child_id`: In-place record deletion via REST.
  - **Artisan Code Generator**:
    - `php artisan make:filament-relation <Resource> <Relation>` scaffolding type-safe relation managers.

---

## [v1.5.0] - 2026-10-31

### Added
- **Multi-Engine Admin Panels & Mobile-First Flutter Engine (`pkg/filament/panel.go`, `pkg/filament/api.go`, `pkg/flutterclient`)**:
  - `PanelEngine` selection (`filament.EngineWeb` SSR default or `filament.EngineFlutter`).
  - `panel.Flutter(distDir...)` fluent method enabling compiled Flutter Web SPA serving and cross-platform native clients.
  - **Standardized Panel REST API (`pkg/filament/api.go`)**:
    - `GET /admin/api/schema`: Complete panel schema discovery (navigation groups, resource definitions, tenant configuration, engine mode, brand metadata).
    - `GET /admin/api/resources/:slug`: Paginated resource listings with search, sort, and filters.
    - `GET /admin/api/resources/:slug/:id`: Single record retrieval.
    - `POST /admin/api/resources/:slug`: Record creation with policy validation.
    - `PUT /admin/api/resources/:slug/:id`: Record update with policy validation.
    - `DELETE /admin/api/resources/:slug/:id`: Record deletion with policy validation.
    - `POST /admin/api/resources/:slug/bulk`: Bulk operations.
    - `GET /admin/api/tenants` & `POST /admin/api/tenants/switch`: Tenancy management for mobile/SPA clients.
    - `GET /admin/api/widgets`: Real-time dashboard stats and charts.
  - **Mobile-First Responsive Flutter Client Generator (`pkg/flutterclient/scaffold.go`)**:
    - Material 3 theme with Dark & Light mode toggle.
    - Adaptive `ResponsiveLayout` supporting mobile phones, tablets, and desktop workstations.
    - **Mobile-First Experience**:
      - One-thumb bottom `NavigationBar` with icons, badges, and smooth animations.
      - Pull-to-refresh (`RefreshIndicator`) for instant table/feed updates.
      - Floating action buttons (`FloatingActionButton`) for one-tap record creation.
      - Bottom-sheet modal forms (`showModalBottomSheet`) optimized for single-hand mobile inputs.
      - Swipe-to-delete dismissible list cards (`Dismissible`) with confirmation feedback.
    - **Tablet & Desktop Experience**:
      - Expandable `NavigationRail` sidebar.
      - High-density data grid tables with column sorting.
      - Split-pane master-detail inspect view.
    - Cross-compiles to Web SPA (`flutter build web`), iOS, Android, macOS, Linux, and Windows (`flutter run`).
  - **Artisan Generator Commands (`pkg/commands/make_filament.go`)**:
    - `php artisan make:filament-panel [name] --engine=flutter`: Scaffolds a Flutter-ready panel provider.
    - `php artisan make:filament-flutter [panel] [--dir=client]`: Scaffolds a ready-to-run mobile-first Flutter admin client connected to GoFilament.

---

## [v1.4.0] - 2026-10-31

### Added
- **Filament Shield & Policy-Based Access Control (`pkg/filament/shield.go`)**:
  - `ShieldUser` interface with `HasRole` and `HasPermission` methods.
  - `SimpleShieldUser` standard model with multi-role hierarchy (`super-admin` > `admin` > user roles).
  - `Policy[T]` interface and `BasePolicy[T]` default allow-all implementation for complete CRUD control (`ViewAny`, `View`, `Create`, `Update`, `Delete`, `DeleteAny`).
  - `filament.Role(roles...)`, `filament.Permission(perm)`, and `filament.Gate(ability, args...)` authorization predicates.
  - **Panel-Level Authorization**:
    - `panel.CanAccess(func(ctx *filament.Context) bool)` guarding dashboard, global search, resources, and custom pages.
    - Automatic redirection to `/admin/login` for unauthenticated requests, and `403 Forbidden` for unauthorized users.
  - **Resource-Level Granular Guards**:
    - `CanViewAny`: Hides resource from sidebar navigation and blocks `/admin/{resource}` with 403.
    - `CanCreate`: Omit "New [Model]" button from table header actions and blocks `GET/POST /admin/{resource}/create` with 403.
    - `CanView`: Gates `GET /admin/{resource}/:id`.
    - `CanEdit`: Omit edit buttons from infolists and blocks `GET/POST /admin/{resource}/:id/edit` with 403.
    - `CanDelete`: Omit delete button from edit views and blocks `GET/POST /admin/{resource}/:id/delete` with 403.
    - `CanDeleteAny`: Blocks bulk delete action on `POST /admin/{resource}/bulk` with 403.
  - **GoLaravel Global Gate Integration**:
    - `res.AuthorizeWithGate("prefix")` automatically wiring GoLaravel's `auth.Gate` (`viewAny_{name}`, `create_{name}`, `update_{name}`, etc.).
  - **Row-Level Action Visibility**:
    - `tableAction.Visible(func(record T) bool)` conditionally displaying actions (e.g. Refund, Approve) on specific table rows.

---

## [v1.3.0] - 2026-10-31

### Added
- **Multi-Tenancy & Tenant Switcher Engine (`pkg/filament/tenant.go`)**:
  - `Tenant` interface and `TenantItem` model for workspace/organization isolation.
  - Automatic tenant resolution pipeline via:
    1. Custom callback (`panel.CurrentTenant(...)`)
    2. Route parameter (`:tenant` with `panel.TenantPathScoping(true)`)
    3. HTTP Cookie (`filament_tenant`)
    4. HTTP Header (`X-Tenant-ID`)
    5. Host subdomain (`acme.domain.com` with `panel.TenantDomainScoping(...)`)
    6. User tenant list loader (`panel.TenantLoader(...)`)
  - **GoLaravel Privacy Layer Integration**:
    - Automatically injects `privacy.WithTenantID` into standard `context.Context` and `c.Request.Context()`.
    - Seamless zero-boilerplate integration with GoLaravel's Ent `TenantScope` and `TenantMutationHook` preventing cross-tenant data leaks.
  - **Topbar Tenant Switcher Dropdown**:
    - Interactive Alpine.js dropdown switcher displaying tenant avatar/initials, name, and total organization count.
    - Tenant list with active checkmark and instant switch URLs (`/admin/tenant/switch?tenant={key}`).
    - Built-in links for Tenant Profile (`panel.TenantProfile(...)`) and New Tenant onboarding (`panel.TenantRegistration(...)`).
  - **Path Scoping Support (`panel.TenantPathScoping(true)`)**:
    - Tenant-scoped navigation links and `panel.TenantURL(ctx, subpath)` generating `/admin/{tenant}/...` routes.

---

## [v1.2.0] - 2026-10-31

### Added
- **Zero-Boilerplate Ent Driver Adapter (`pkg/entdriver`)**:
  - `entdriver.BindClient(resource, client.User)` or `gofilament.BindEntClient(resource, client.User)`.
  - Automatic query pagination (`Count`, `Limit`, `Offset`, `All`) on any Ent query builder.
  - Automatic `Create` and `Update` form data reflection mapper supporting typed setters (`SetName`, `SetEmail`, etc.).
  - Automatic string ID type conversion to model primary key type (`int`, `int64`, `string`, `uuid.UUID`).
  - Automatic `DeleteOneID(id)` and bulk delete execution.

---

## [v1.1.0] - 2026-10-31

### Added
- **Ent Auto-Scaffolding Generator (`artisan make:filament-resource Model --generate`)**:
  - AST schema inspector (`pkg/codegen`) scanning `app/schema/*.go` and `schema/*.go`.
  - Automatic Ent field mapping:
    - `field.String` (emails) $\rightarrow$ `forms.TextInput().Email().Required()`, `tables.TextColumn().Copyable()`
    - `field.String` (passwords/sensitive) $\rightarrow$ `forms.TextInput().Password().RequiredOnCreate().Hash()`
    - `field.Enum` $\rightarrow$ `forms.Select().Options()`, `tables.BadgeColumn()`, `tables.SelectFilter()`
    - `field.Bool` $\rightarrow$ `forms.Toggle()`, `tables.IconColumn().Boolean()`, `tables.TernaryFilter()`
    - `field.Time` $\rightarrow$ `forms.DateTimePicker()`, `tables.TextColumn().DateTime()`
    - `field.Float / Int` (money) $\rightarrow$ `forms.TextInput().Numeric().Prefix("$")`, `tables.TextColumn().Money("USD")`
  - Automatic `RelationManager` generation for graph edges (`edge.To("items", LineItem.Type)` $\rightarrow$ `relations/items_relation_manager.go`).

---

## [v1.0.0] - 2026-10-31

### Initial Production Release 🎉

GoFilament is a premier, batteries-included administrative toolkit and rapid application framework built natively on top of **GoLaravel** and **Ent ORM**.

---

### ⚡ Panel Builder Architecture (`pkg/filament`)
- **Fluent Panel Configuration**: Multi-panel support (`admin`, `app`, `portal`), configurable base path, brand name, logo, favicon, dark mode, collapsible desktop sidebar, and navigation grouping.
- **Global Search**: Cross-resource search with debounced autocomplete query dropdown at `/admin/global-search` supporting both JSON and HTML modes.
- **Built-In Authentication**: Pre-configured login screen (`/admin/login`), session handling, and topbar notification drawer.
- **Context Management (`filament.Context`)**: High-performance request context wrapper providing panel metadata, active tenant, and authenticated user.

---

### 📝 Form Builder Engine (`pkg/forms`)
- **15+ Input Fields**: `TextInput`, `Textarea`, `Select`, `Toggle`, `Checkbox`, `CheckboxList`, `Radio`, `DatePicker`, `TimePicker`, `FileUpload`, `ColorPicker`, `TagsInput`, `KeyValue`, `CodeEditor`, `MarkdownEditor`, and `Hidden`.
- **Layout Containers**: `Section` (with headers and descriptions), `Grid` (multi-column responsive), `Tabs`, `Fieldset`, `Split`, `Wizard` (multi-step progress flow), and `Repeater` (dynamic nested arrays).
- **Server-Driven Reactivity (`.Live()`)**: Micro-swaps powered by HTMX (`POST /admin/:resource/live`) and dynamic `.AfterStateUpdated()` callbacks with sub-millisecond execution (10.8 µs form rendering).

---

### 📊 Table Builder Engine (`pkg/tables`)
- **Compile-Time Generics (`Table[T]`)**: Zero reflection overhead for data rendering.
- **Columns**: `TextColumn` (with date/money formatting and copyable tooltips), `BadgeColumn` (dynamic status colors), `IconColumn` (boolean checkmarks and state-mapped SVGs), `ColorColumn` (hex preview swatches), `ToggleColumn`, `SelectColumn`, and `TextInputColumn`.
- **Filtering & Search**: `SelectFilter`, `TernaryFilter`, column-specific search, and global table query matching.
- **Actions & Bulk Operations**: Inline row actions (`ViewAction`, `EditAction`, `DeleteAction`), header actions, multi-record bulk delete, and native streaming CSV export.

---

### 🗂️ Ent Resource Engine (`Resource[T]`)
- **CRUD Lifecycle**: Automatically generates `ListRecords`, `CreateRecord`, `ViewRecord`, `EditRecord`, `DeleteRecord`, and `BulkActions`.
- **Relation Managers (`RelationManager`)**: Nested parent-child relationship tables embedded within resource pages.

---

### 📈 Infolists, Widgets & Actions
- **Infolists (`pkg/infolists`)**: Read-only schemas with `TextEntry`, `BadgeEntry`, `IconEntry`, `ImageEntry`, `RepeatableEntry`, and `Section`.
- **Dashboard Studio (`pkg/widgets`)**: `StatsOverviewWidget` with dynamic SVG sparklines, `ChartWidget` (Chart.js line, bar, pie), and `TableWidget`.
- **Action Engine (`pkg/actions`)**: Modal forms, slide-overs, confirmation dialogs, and policy authorization checks.
- **Notifications Engine (`pkg/notifications`)**: Toast alerts with success, warning, danger, and info levels.

---

### 🛠️ Artisan CLI Generators (`pkg/commands`)
- `artisan make:filament-panel <Name>`
- `artisan make:filament-resource <Name>`
- `artisan make:filament-page <Name>`
- `artisan make:filament-widget <Name>`
- `artisan make:filament-relation <Resource> <Relation>`
