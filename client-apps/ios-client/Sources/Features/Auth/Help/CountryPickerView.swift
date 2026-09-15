import SwiftUI
import UIKit

struct CountryPickerView: View {
    let selectedIso: String
    let onSelect: (DialCountry) -> Void
    let onClose: () -> Void

    @Environment(\.uiScale) private var scale
    @State private var query = ""

    private var sections: [CountrySection] { DialCountries.grouped(query: query) }

    var body: some View {
        VStack(spacing: 0) {
            header
            search
            if sections.isEmpty {
                AppText("No results", style: Type.caption, color: Light.sub, alignment: .center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                CountryTable(
                    sections: sections,
                    selectedIso: selectedIso,
                    onSelect: onSelect
                )
                .ignoresSafeArea(.keyboard, edges: .bottom)
            }
        }
        .background(Light.background.ignoresSafeArea())
        .statusBar(lightBackground: true)
    }

    private var header: some View {
        ZStack {
            AppText("Select country/region", style: Type.labelStrong, color: Light.text, alignment: .center)
            HStack {
                Button(action: onClose) {
                    Icon.close(16 * scale)
                        .frame(width: 36 * scale, height: 36 * scale)
                        .contentShape(Rectangle())
                }
                .buttonStyle(PressScaleStyle(pressedScale: 0.92))
                .accessibilityLabel("Close")
                Spacer(minLength: 0)
            }
            .padding(.leading, 12 * scale)
        }
        .frame(height: 52 * scale)
    }

    private var search: some View {
        HStack(spacing: 8 * scale) {
            Icon.search(18 * scale, tint: Light.muted)
            TextField("Search countries and regions", text: $query)
                .font(Type.body.family.font(size: Type.body.size * scale, weight: Type.body.weight))
                .foregroundStyle(Light.text)
                .tint(Dark.primary)
            ClearFieldButton(visible: !query.isEmpty) { query = "" }
        }
        .padding(.horizontal, 16 * scale)
        .frame(height: 52 * scale)
        .background(Light.input)
        .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 6 * scale, style: .continuous)
                .strokeBorder(Light.borderStrong, lineWidth: 1.5 * scale)
        )
        .padding(.horizontal, 16 * scale)
        .padding(.vertical, 8 * scale)
    }
}

/// UIKit table + native section index. SwiftUI `List` rebuilds cells on every
/// scrub; UITableView reuses rows and the A–Z rail is drawn by the system.
private struct CountryTable: UIViewRepresentable {
    var sections: [CountrySection]
    var selectedIso: String
    var onSelect: (DialCountry) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(sections: sections, selectedIso: selectedIso, onSelect: onSelect)
    }

    func makeUIView(context: Context) -> UITableView {
        let table = UITableView(frame: .zero, style: .plain)
        table.dataSource = context.coordinator
        table.delegate = context.coordinator
        table.rowHeight = 48
        table.estimatedRowHeight = 48
        table.sectionHeaderHeight = 28
        table.estimatedSectionHeaderHeight = 28
        table.separatorInset = UIEdgeInsets(top: 0, left: 20, bottom: 0, right: 24)
        table.backgroundColor = .white
        table.sectionIndexColor = UIColor(red: 0.545, green: 0.361, blue: 0.965, alpha: 1)
        table.sectionIndexBackgroundColor = .clear
        table.sectionIndexTrackingBackgroundColor = .clear
        table.delaysContentTouches = false
        table.keyboardDismissMode = .onDrag
        table.tableFooterView = UIView()
        return table
    }

    func updateUIView(_ table: UITableView, context: Context) {
        let changed = context.coordinator.sections != sections
            || context.coordinator.selectedIso != selectedIso
        context.coordinator.sections = sections
        context.coordinator.selectedIso = selectedIso
        context.coordinator.onSelect = onSelect
        if changed {
            table.reloadData()
        }
    }

    final class Coordinator: NSObject, UITableViewDataSource, UITableViewDelegate {
        var sections: [CountrySection]
        var selectedIso: String
        var onSelect: (DialCountry) -> Void

        init(sections: [CountrySection], selectedIso: String, onSelect: @escaping (DialCountry) -> Void) {
            self.sections = sections
            self.selectedIso = selectedIso
            self.onSelect = onSelect
        }

        func numberOfSections(in tableView: UITableView) -> Int { sections.count }

        func tableView(_ tableView: UITableView, numberOfRowsInSection section: Int) -> Int {
            sections[section].countries.count
        }

        func tableView(_ tableView: UITableView, titleForHeaderInSection section: Int) -> String? {
            String(sections[section].letter)
        }

        func sectionIndexTitles(for tableView: UITableView) -> [String]? {
            sections.map { String($0.letter) }
        }

        func tableView(_ tableView: UITableView, sectionForSectionIndexTitle title: String, at index: Int) -> Int {
            index
        }

        func tableView(_ tableView: UITableView, cellForRowAt indexPath: IndexPath) -> UITableViewCell {
            let id = "country"
            let cell = tableView.dequeueReusableCell(withIdentifier: id)
                ?? UITableViewCell(style: .value1, reuseIdentifier: id)
            let country = sections[indexPath.section].countries[indexPath.row]
            let selected = country.iso == selectedIso
            cell.textLabel?.text = country.name
            cell.detailTextLabel?.text = country.label
            cell.textLabel?.font = .systemFont(ofSize: 15)
            cell.detailTextLabel?.font = .systemFont(ofSize: 15)
            cell.textLabel?.textColor = selected
                ? UIColor(red: 0.545, green: 0.361, blue: 0.965, alpha: 1)
                : UIColor(white: 0.067, alpha: 1)
            cell.detailTextLabel?.textColor = selected
                ? UIColor(red: 0.545, green: 0.361, blue: 0.965, alpha: 1)
                : UIColor(white: 0.533, alpha: 1)
            cell.backgroundColor = .white
            cell.selectionStyle = .none
            return cell
        }

        func tableView(_ tableView: UITableView, didSelectRowAt indexPath: IndexPath) {
            onSelect(sections[indexPath.section].countries[indexPath.row])
        }
    }
}
