/// An open connection to a print bridge: JSON messages both ways. [messages]
/// ends when the connection does.
class PrintLink {
  PrintLink({required this.messages, required this.send, required this.close});

  final Stream<String> messages;
  final void Function(String message) send;
  final void Function() close;
}

/// Opens a [PrintLink], or throws.
typedef PrintLinkOpener = Future<PrintLink> Function();
